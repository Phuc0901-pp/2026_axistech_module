package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func newGovWaveTestEnv(t *testing.T) (*Handler, *repository.Store, http.Handler) {
	t.Helper()
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &windTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gov-wave-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "gov-wave-key",
	})
	return h, store, router
}

func TestGUT084_TableJitterFixAndSavedComposites3PerPage(t *testing.T) {
	_, _, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	appCSS := fetch("/css/app.css")
	if strings.Contains(appCSS, ".data-table tbody tr { animation: row-fade-in") {
		t.Fatal("app.css must not re-run row-fade-in on every .data-table tbody tr")
	}
	chartsJS := fetch("/js/charts.js")
	if !strings.Contains(chartsJS, "if (!frameMs)") {
		t.Fatal("charts.js must guard updateInteractiveChrome out of 30fps rAF pulse ticks")
	}
	appJS := fetch("/js/app.js")
	if !strings.Contains(appJS, "lastDevTableSig") || !strings.Contains(appJS, "renderSavedComposites") {
		t.Fatal("app.js missing lastDevTableSig or renderSavedComposites")
	}
	indexHTML := fetch("/index.html")
	for _, idTok := range []string{`id="savedCompositesCard"`, `id="compositeDetailWorkspace"`, `id="erpCompositeRegForm"`, `id="erpCompositeCompareCard"`} {
		if !strings.Contains(indexHTML, idTok) {
			t.Fatalf("index.html missing %s", idTok)
		}
	}

	// Fetch catalog token
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct{ Token string `json:"token"` } `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if len(cat.Devices) == 0 {
		t.Fatal("expected at least 1 device in catalog")
	}

	// Create 4 saved composite APIs
	var firstID string
	for i := 1; i <= 4; i++ {
		body := `{"title":"Bundle ` + string(rune('0'+i)) + `","device_tokens":["` + cat.Devices[0].Token + `"],"forecast_tokens":[]}`
		req := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(body))
		req.Header.Set("X-API-Key", "gov-wave-key")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create composite %d expected 201, got %d: %s", i, rec.Code, rec.Body.String())
		}
		var out struct{ ID string `json:"id"` }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if i == 1 {
			firstID = out.ID
		}
	}

	// Verify 3 records/page pagination
	p1Req := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/saved?page=1&page_size=3", nil)
	p1Req.Header.Set("X-API-Key", "gov-wave-key")
	p1Rec := httptest.NewRecorder()
	router.ServeHTTP(p1Rec, p1Req)
	var p1 struct {
		Items      []domain.SavedCompositeModule `json:"items"`
		Pagination domain.PaginationMeta         `json:"pagination"`
	}
	_ = json.Unmarshal(p1Rec.Body.Bytes(), &p1)
	if len(p1.Items) != 3 || p1.Pagination.TotalCount != 4 || p1.Pagination.TotalPages != 2 {
		t.Fatalf("expected page 1 len=3 total=4 pages=2, got len=%d meta=%+v", len(p1.Items), p1.Pagination)
	}

	// Delete saved composite
	delReq := httptest.NewRequest(http.MethodDelete, "/api/tbsgagtech/v1/modules/composite/saved/"+firstID, nil)
	delReq.Header.Set("X-API-Key", "gov-wave-key")
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete composite expected 200, got %d", delRec.Code)
	}
}

func TestGUT085_AuditTrailPublishedModulesAndIPSummary(t *testing.T) {
	h, _, router := newGovWaveTestEnv(t)
	r1 := httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_a", nil)
	r1.RemoteAddr = "10.1.1.10:5000"
	h.access.RecordAccess(context.Background(), r1, "API_PAGE", r1.URL.Path, "Station A", 1, 200)
	r2 := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_a", nil)
	r2.RemoteAddr = "10.1.1.10:5001"
	h.access.RecordAccess(context.Background(), r2, "API_DATA", r2.URL.Path, "Station A", 1, 200)
	r3 := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_b", nil)
	r3.RemoteAddr = "10.1.1.20:5002"
	h.access.RecordAccess(context.Background(), r3, "API_DATA", r3.URL.Path, "Station B", 1, 200)

	req := httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/modules-audit?page=1&page_size=5", nil)
	req.Header.Set("X-API-Key", "gov-wave-key")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("modules-audit expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		PublishedTotal int                         `json:"published_total"`
		TotalHits      int64                       `json:"total_access_hits"`
		UniqueIPCount  int                         `json:"unique_ip_count"`
		IPRows         []domain.IPAccessSummaryRow `json:"ip_rows"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.PublishedTotal < 1 || out.TotalHits != 3 || out.UniqueIPCount != 2 || len(out.IPRows) != 2 {
		t.Fatalf("unexpected modules-audit summary: %+v", out)
	}
}

func TestGUT086_ThresholdAlertCRUDAndEvaluation(t *testing.T) {
	h, store, router := newGovWaveTestEnv(t)
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct {
			Token    string `json:"token"`
			DeviceID string `json:"device_id"`
		} `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	devTok := cat.Devices[0].Token
	devID := cat.Devices[0].DeviceID

	// Ensure a known reading (temperature = 30.0) exists in store snapshot
	projects := store.GetProjects()
	temp := 30.0
	store.SaveProjectData(projects[0].ID, store.GetDevices(projects[0].ID), []domain.DeviceSnapshot{
		{DeviceID: devID, Status: "LIVE", Readings: []domain.TelemetryReading{{DeviceID: devID, Metric: "temperature", Value: &temp, Unit: "°C", TimestampUTC: time.Now().UTC()}}},
	}, nil, nil, nil, nil, nil, nil, nil)

	body := `{"module_token":"` + devTok + `","metric":"temperature","condition":"in_range","min_value":25,"max_value":35,"notify_email":"ops@tanbaocorp.vn","cooldown_min":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/thresholds", strings.NewReader(body))
	req.Header.Set("X-API-Key", "gov-wave-key")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create threshold expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created domain.ModuleAlertThreshold
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// First eval triggers; second eval inside 30m cooldown skips
	if n := h.EvaluateAlertThresholds(context.Background()); n != 1 {
		t.Fatalf("expected 1 threshold trigger, got %d", n)
	}
	if n := h.EvaluateAlertThresholds(context.Background()); n != 0 {
		t.Fatalf("expected 0 triggers within cooldown, got %d", n)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/tbsgagtech/v1/modules/thresholds/"+created.ID, nil)
	delReq.Header.Set("X-API-Key", "gov-wave-key")
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete threshold expected 200, got %d", delRec.Code)
	}
}

func TestGUT087_ModuleUser24hActivationLoginAndAuditManagement(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	modTok := "dev_sample_gut087"

	// 1. Register -> PENDING_ACTIVATION with dry-run preview link
	regBody := `{"module_token":"` + modTok + `","full_name":"Tester","email":"tester@tanbaocorp.vn","password":"StrongPassword!2026"}`
	regReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register", strings.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register expected 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var regOut struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		PreviewURL string `json:"activation_preview_url"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	if regOut.Status != "PENDING_ACTIVATION" || !strings.Contains(regOut.PreviewURL, "/tbsgagtech/v1/activate?token=") {
		t.Fatalf("unexpected register response: %+v", regOut)
	}

	// 2. Login before activation -> 403
	loginBody := `{"module_token":"` + modTok + `","email":"tester@tanbaocorp.vn","password":"StrongPassword!2026"}`
	preLoginRec := httptest.NewRecorder()
	router.ServeHTTP(preLoginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if preLoginRec.Code != http.StatusForbidden {
		t.Fatalf("login before activation expected 403, got %d", preLoginRec.Code)
	}

	// 3. Activate via 24h link -> 200 ACTIVE
	actRec := httptest.NewRecorder()
	router.ServeHTTP(actRec, httptest.NewRequest(http.MethodGet, regOut.PreviewURL, nil))
	if actRec.Code != http.StatusOK || !strings.Contains(actRec.Body.String(), "thành công") {
		t.Fatalf("activation expected 200 success, got %d", actRec.Code)
	}

	// Re-using activation link -> 404
	reuseRec := httptest.NewRecorder()
	router.ServeHTTP(reuseRec, httptest.NewRequest(http.MethodGet, regOut.PreviewURL, nil))
	if reuseRec.Code != http.StatusNotFound {
		t.Fatalf("reused activation link expected 404, got %d", reuseRec.Code)
	}

	// 4. Login after activation -> 200 + scoped cookie -> /auth/me true
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login after activation expected 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var modCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "axs_mod_session" {
			modCookie = c
		}
	}
	if modCookie == nil {
		t.Fatal("expected axs_mod_session cookie on module login")
	}
	meReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/auth/me?module_token="+url.QueryEscape(modTok), nil)
	meReq.AddCookie(modCookie)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	if !strings.Contains(meRec.Body.String(), `"authenticated":true`) {
		t.Fatalf("expected authenticated:true for active module session, got %s", meRec.Body.String())
	}

	// 5. Admin lists users & locks user -> login returns 423
	listReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/modules/users?page=1&page_size=5", nil)
	listReq.Header.Set("X-API-Key", "gov-wave-key")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "tester@tanbaocorp.vn") {
		t.Fatalf("admin list users failed: %d %s", listRec.Code, listRec.Body.String())
	}
	lockReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/modules/users/"+regOut.ID+"/status", strings.NewReader(`{"action":"lock"}`))
	lockReq.Header.Set("X-API-Key", "gov-wave-key")
	lockRec := httptest.NewRecorder()
	router.ServeHTTP(lockRec, lockReq)
	if lockRec.Code != http.StatusOK {
		t.Fatalf("admin lock failed: %d %s", lockRec.Code, lockRec.Body.String())
	}
	lockedLoginRec := httptest.NewRecorder()
	router.ServeHTTP(lockedLoginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if lockedLoginRec.Code != http.StatusLocked {
		t.Fatalf("locked user login expected 423, got %d", lockedLoginRec.Code)
	}

	// 6. Expired 24h token check
	u, _ := store.GetModuleUserByID(regOut.ID)
	u.Status = "PENDING_ACTIVATION"
	u.ActivationTokenHash = sha256Hex("expired-raw-token")
	u.ActivationExpiresAtUTC = time.Now().UTC().Add(-2 * time.Hour)
	store.UpsertModuleUser(u)
	expRec := httptest.NewRecorder()
	router.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/activate?token=expired-raw-token", nil))
	if expRec.Code != http.StatusGone {
		t.Fatalf("expired activation token expected 410, got %d", expRec.Code)
	}
}

func TestGUT088_ModuleUserPasswordEmailAndFirstLoginChange(t *testing.T) {
	h, store, router := newGovWaveTestEnv(t)
	modTok := "dev_sample_gut088"
	initPw := "InitPass!2026"
	newPw := "UpdatedPass!2026"

	// 1. Register sets must_change_password: true and activation email renders initial password + API Page URL
	regBody := `{"module_token":"` + modTok + `","full_name":"Khách Hàng A","email":"guest88@tanbaocorp.vn","password":"` + initPw + `"}`
	regReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register", strings.NewReader(regBody))
	regReq.Host = "axistech.example.com"
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register expected 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var regOut struct {
		ID         string `json:"id"`
		PreviewURL string `json:"activation_preview_url"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	u, ok := store.GetModuleUserByID(regOut.ID)
	if !ok || !u.MustChangePassword {
		t.Fatalf("expected stored user must_change_password=true, ok=%v user=%+v", ok, u)
	}
	_, emailHTML := h.buildActivationEmailHTML(regReq, u, "raw-tok-88", initPw)
	if !strings.Contains(emailHTML, initPw) || !strings.Contains(emailHTML, "guest88@tanbaocorp.vn") || !strings.Contains(emailHTML, "/tbsgagtech/v1/modules/devices/"+modTok) {
		t.Fatalf("activation email missing credentials or page link: %s", emailHTML)
	}
	_, resendHTML := h.buildActivationEmailHTML(regReq, u, "raw-tok-88", "")
	if strings.Contains(resendHTML, initPw) {
		t.Fatalf("resend email must not include plaintext password when empty")
	}

	// 2. Activate & Login returns must_change_password: true
	actRec := httptest.NewRecorder()
	router.ServeHTTP(actRec, httptest.NewRequest(http.MethodGet, regOut.PreviewURL, nil))
	if actRec.Code != http.StatusOK {
		t.Fatalf("activation expected 200, got %d", actRec.Code)
	}
	loginBody := `{"module_token":"` + modTok + `","email":"guest88@tanbaocorp.vn","password":"` + initPw + `"}`
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if loginRec.Code != http.StatusOK || !strings.Contains(loginRec.Body.String(), `"must_change_password":true`) {
		t.Fatalf("login expected 200 with must_change_password:true, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var modCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "axs_mod_session" {
			modCookie = c
		}
	}
	if modCookie == nil {
		t.Fatal("expected axs_mod_session cookie")
	}

	// 3. GET /auth/me returns must_change_password: true
	meReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/auth/me?module_token="+url.QueryEscape(modTok), nil)
	meReq.AddCookie(modCookie)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	if !strings.Contains(meRec.Body.String(), `"must_change_password":true`) {
		t.Fatalf("expected /auth/me must_change_password:true, got %s", meRec.Body.String())
	}

	// 4. Reject unauthenticated change-password (401), wrong current password (400), same password (400), accept valid change (200)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/change-password", strings.NewReader(`{"module_token":"`+modTok+`","current_password":"`+initPw+`","new_password":"`+newPw+`"}`)))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth change-password expected 401, got %d", unauthRec.Code)
	}

	badCurrReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/change-password", strings.NewReader(`{"module_token":"`+modTok+`","current_password":"WrongPassword!","new_password":"`+newPw+`"}`))
	badCurrReq.AddCookie(modCookie)
	badCurrRec := httptest.NewRecorder()
	router.ServeHTTP(badCurrRec, badCurrReq)
	if badCurrRec.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password expected 400, got %d: %s", badCurrRec.Code, badCurrRec.Body.String())
	}

	samePwReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/change-password", strings.NewReader(`{"module_token":"`+modTok+`","current_password":"`+initPw+`","new_password":"`+initPw+`"}`))
	samePwReq.AddCookie(modCookie)
	samePwRec := httptest.NewRecorder()
	router.ServeHTTP(samePwRec, samePwReq)
	if samePwRec.Code != http.StatusBadRequest {
		t.Fatalf("same password expected 400, got %d: %s", samePwRec.Code, samePwRec.Body.String())
	}

	okChgReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/change-password", strings.NewReader(`{"module_token":"`+modTok+`","current_password":"`+initPw+`","new_password":"`+newPw+`"}`))
	okChgReq.AddCookie(modCookie)
	okChgRec := httptest.NewRecorder()
	router.ServeHTTP(okChgRec, okChgReq)
	if okChgRec.Code != http.StatusOK || !strings.Contains(okChgRec.Body.String(), `"must_change_password":false`) {
		t.Fatalf("change-password expected 200 with must_change_password:false, got %d: %s", okChgRec.Code, okChgRec.Body.String())
	}

	// 5. Old password fails (401), new password succeeds (200, must_change_password: false)
	oldLoginRec := httptest.NewRecorder()
	router.ServeHTTP(oldLoginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if oldLoginRec.Code != http.StatusUnauthorized {
		t.Fatalf("old password login expected 401, got %d", oldLoginRec.Code)
	}
	newLoginBody := `{"module_token":"` + modTok + `","email":"guest88@tanbaocorp.vn","password":"` + newPw + `"}`
	newLoginRec := httptest.NewRecorder()
	router.ServeHTTP(newLoginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(newLoginBody)))
	if newLoginRec.Code != http.StatusOK || !strings.Contains(newLoginRec.Body.String(), `"must_change_password":false`) {
		t.Fatalf("new password login expected 200 with must_change_password:false, got %d: %s", newLoginRec.Code, newLoginRec.Body.String())
	}
}

func TestGUT089_DeleteModuleUserAdmin(t *testing.T) {
	_, _, router := newGovWaveTestEnv(t)
	modTok := "dev_sample_gut089"
	pw := "DeleteMe!2026"

	regBody := `{"module_token":"` + modTok + `","full_name":"Delete Tester","email":"del89@tanbaocorp.vn","password":"` + pw + `"}`
	regReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register", strings.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register expected 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var regOut struct {
		ID         string `json:"id"`
		PreviewURL string `json:"activation_preview_url"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)

	actRec := httptest.NewRecorder()
	router.ServeHTTP(actRec, httptest.NewRequest(http.MethodGet, regOut.PreviewURL, nil))
	if actRec.Code != http.StatusOK {
		t.Fatalf("activate expected 200, got %d", actRec.Code)
	}

	loginBody := `{"module_token":"` + modTok + `","email":"del89@tanbaocorp.vn","password":"` + pw + `"}`
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login expected 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var modCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "axs_mod_session" {
			modCookie = c
		}
	}
	if modCookie == nil {
		t.Fatal("expected axs_mod_session cookie")
	}

	// 1. Delete user via admin API
	delReq := httptest.NewRequest(http.MethodDelete, "/api/erp/v1/modules/users/"+regOut.ID, nil)
	delReq.Header.Set("X-API-Key", "gov-wave-key")
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"deleted":true`) {
		t.Fatalf("delete user expected 200 with deleted:true, got %d: %s", delRec.Code, delRec.Body.String())
	}

	// 2. Existing session cookie immediately invalid
	meReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/auth/me?module_token="+url.QueryEscape(modTok), nil)
	meReq.AddCookie(modCookie)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	if !strings.Contains(meRec.Body.String(), `"authenticated":false`) {
		t.Fatalf("deleted user session expected authenticated:false, got %s", meRec.Body.String())
	}

	// 3. Subsequent login fails (401) and deleting again returns 404
	reLoginRec := httptest.NewRecorder()
	router.ServeHTTP(reLoginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if reLoginRec.Code != http.StatusUnauthorized {
		t.Fatalf("deleted user login expected 401, got %d", reLoginRec.Code)
	}
	delAgainReq := httptest.NewRequest(http.MethodDelete, "/api/erp/v1/modules/users/"+regOut.ID, nil)
	delAgainReq.Header.Set("X-API-Key", "gov-wave-key")
	delAgainRec := httptest.NewRecorder()
	router.ServeHTTP(delAgainRec, delAgainReq)
	if delAgainRec.Code != http.StatusNotFound {
		t.Fatalf("deleting missing user expected 404, got %d", delAgainRec.Code)
	}
}

func TestGUT090_CompositeChildThresholdAuthAndUI(t *testing.T) {
	h, _, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	if !strings.Contains(fetch("/css/app.css"), "[hidden] { display: none !important; }") {
		t.Fatal("app.css must enforce [hidden] { display: none !important; }")
	}
	mvHTML := fetch("/module-view.html")
	for _, needle := range []string{`id="standaloneUserBadge"`, `id="stThresholdSource"`} {
		if !strings.Contains(mvHTML, needle) {
			t.Fatalf("module-view.html missing %s", needle)
		}
	}
	if !strings.Contains(fetch("/js/module-view.js"), "getThresholdSources") {
		t.Fatal("module-view.js missing getThresholdSources")
	}

	// Fetch catalog devices
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct{ Token string `json:"token"` } `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if len(cat.Devices) < 1 {
		t.Fatalf("expected at least 1 catalog device, got %d", len(cat.Devices))
	}
	childDevTok := cat.Devices[0].Token
	otherDevTok, err := h.tokens.EncodeDeviceToken("proj-other", "dev-other")
	if err != nil {
		t.Fatalf("EncodeDeviceToken failed: %v", err)
	}

	// Create composite containing only childDevTok
	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(`{"title":"CMP90","device_tokens":["`+childDevTok+`"],"forecast_tokens":[]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	if cmpRec.Code != http.StatusCreated {
		t.Fatalf("create composite expected 201, got %d: %s", cmpRec.Code, cmpRec.Body.String())
	}
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	// Register, activate, and login a user scoped to cmpOut.Token
	pw := "CompUser!2026"
	regReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register", strings.NewReader(`{"module_token":"`+cmpOut.Token+`","full_name":"Comp User","email":"comp90@tanbaocorp.vn","password":"`+pw+`"}`))
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)
	var regOut struct{ PreviewURL string `json:"activation_preview_url"` }
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, regOut.PreviewURL, nil))

	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(`{"module_token":"`+cmpOut.Token+`","email":"comp90@tanbaocorp.vn","password":"`+pw+`"}`)))
	var modCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "axs_mod_session" {
			modCookie = c
		}
	}
	if modCookie == nil {
		t.Fatal("expected axs_mod_session cookie")
	}

	// 1. POST threshold for childDevTok inside composite -> 201
	thrReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/thresholds", strings.NewReader(`{"module_token":"`+childDevTok+`","module_label":"Child Dev","metric":"temperature","condition":"out_of_range","min_value":10,"max_value":40,"notify_email":"comp90@tanbaocorp.vn","cooldown_min":15}`))
	thrReq.AddCookie(modCookie)
	thrReq.Header.Set("Content-Type", "application/json")
	thrRec := httptest.NewRecorder()
	router.ServeHTTP(thrRec, thrReq)
	if thrRec.Code != http.StatusCreated {
		t.Fatalf("child threshold create expected 201, got %d: %s", thrRec.Code, thrRec.Body.String())
	}
	var created domain.ModuleAlertThreshold
	_ = json.Unmarshal(thrRec.Body.Bytes(), &created)

	// 2. GET thresholds for cmpOut.Token includes the child rule
	listReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/thresholds?module_token="+url.QueryEscape(cmpOut.Token), nil)
	listReq.AddCookie(modCookie)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), created.ID) {
		t.Fatalf("composite threshold list expected rule %s, got %d: %s", created.ID, listRec.Code, listRec.Body.String())
	}

	// 3. POST threshold for unrelated otherDevTok -> 401
	denyReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/thresholds", strings.NewReader(`{"module_token":"`+otherDevTok+`","metric":"temperature","condition":"out_of_range","min_value":10,"max_value":40,"notify_email":"comp90@tanbaocorp.vn"}`))
	denyReq.AddCookie(modCookie)
	denyReq.Header.Set("Content-Type", "application/json")
	denyRec := httptest.NewRecorder()
	router.ServeHTTP(denyRec, denyReq)
	if denyRec.Code != http.StatusUnauthorized {
		t.Fatalf("unrelated device threshold expected 401, got %d: %s", denyRec.Code, denyRec.Body.String())
	}

	// 4. DELETE child threshold -> 200
	delReq := httptest.NewRequest(http.MethodDelete, "/api/tbsgagtech/v1/modules/thresholds/"+created.ID, nil)
	delReq.AddCookie(modCookie)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("child threshold delete expected 200, got %d: %s", delRec.Code, delRec.Body.String())
	}
}

func TestGUT091_AdminUniversalAccessToAllModulePages(t *testing.T) {
	h, _, router := newGovWaveTestEnv(t)
	if err := h.auth.RegisterUser("rootadmin@tanbaocorp.vn", "Root Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatalf("register admin failed: %v", err)
	}
	if err := h.auth.RegisterUser("viewer@tanbaocorp.vn", "Read Viewer", "VIEWER", "ViewerPass!2026"); err != nil {
		t.Fatalf("register viewer failed: %v", err)
	}

	// 1. Admin signs in via module login endpoint on any token -> receives axistech_session cookie
	loginBody := `{"module_token":"cmp_any_bundle","email":"rootadmin@tanbaocorp.vn","password":"AdminPass!2026"}`
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(loginBody)))
	if loginRec.Code != http.StatusOK || !strings.Contains(loginRec.Body.String(), `"admin_session":true`) || !strings.Contains(loginRec.Body.String(), `"is_module_user":false`) {
		t.Fatalf("admin module login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	var adminCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == security.SessionCookieName {
			adminCookie = c
		}
	}
	if adminCookie == nil {
		t.Fatal("expected axistech_session cookie on admin module login")
	}

	// 2. Admin session passes /auth/me on ALL module token kinds (devices, forecast, composite)
	for _, tok := range []string{"dev_any_1", "fcp_any_2", "cmp_other_3"} {
		meReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/auth/me?module_token="+url.QueryEscape(tok), nil)
		meReq.AddCookie(adminCookie)
		meRec := httptest.NewRecorder()
		router.ServeHTTP(meRec, meReq)
		body := meRec.Body.String()
		if meRec.Code != http.StatusOK ||
			!strings.Contains(body, `"authenticated":true`) ||
			!strings.Contains(body, `"admin_session":true`) ||
			!strings.Contains(body, `"is_module_user":false`) ||
			!strings.Contains(body, `"must_change_password":false`) {
			t.Fatalf("admin /auth/me failed for %s: %d %s", tok, meRec.Code, body)
		}
	}

	// 3. VIEWER ERP session is NOT granted universal admin access
	viewerUser, _, ok := h.auth.Authenticate(context.Background(), "viewer@tanbaocorp.vn", "ViewerPass!2026")
	if !ok {
		t.Fatal("expected viewer auth success")
	}
	viewerTok, err := h.auth.SignSession(viewerUser, time.Hour)
	if err != nil {
		t.Fatalf("SignSession viewer failed: %v", err)
	}
	viewerMeReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/auth/me?module_token=dev_any_1", nil)
	viewerMeReq.AddCookie(&http.Cookie{Name: security.SessionCookieName, Value: viewerTok})
	viewerMeRec := httptest.NewRecorder()
	router.ServeHTTP(viewerMeRec, viewerMeReq)
	if !strings.Contains(viewerMeRec.Body.String(), `"authenticated":false`) {
		t.Fatalf("viewer must not get universal admin access, got %s", viewerMeRec.Body.String())
	}
}

func TestGUT092_SaveAndReloadCompositeComparePairs(t *testing.T) {
	_, _, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	if !strings.Contains(fetch("/index.html"), `id="erpSaveComparePairsBtn"`) {
		t.Fatal("index.html missing erpSaveComparePairsBtn")
	}
	if !strings.Contains(fetch("/module-view.html"), `id="saveComparePairsBtn"`) {
		t.Fatal("module-view.html missing saveComparePairsBtn")
	}

	// Create composite
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct{ Token string `json:"token"` } `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	devTok := cat.Devices[0].Token

	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(`{"title":"CMP92","device_tokens":["`+devTok+`"],"forecast_tokens":[]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	if cmpRec.Code != http.StatusCreated {
		t.Fatalf("create composite expected 201, got %d: %s", cmpRec.Code, cmpRec.Body.String())
	}
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	payload := `{"module_token":"` + cmpOut.Token + `","pairs":[{"id":"p1","source_a":"dev:` + devTok + `","metric_a":"temperature","source_b":"dev:` + devTok + `","metric_b":"humidity"},{"id":"p2","source_a":"dev:` + devTok + `","metric_a":"pressure","source_b":"dev:` + devTok + `","metric_b":"temperature"}]}`

	// 1. Unauthenticated -> 401
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite/compare-pairs", strings.NewReader(payload)))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated save compare pairs expected 401, got %d", unauthRec.Code)
	}

	// 2. Admin (API key) saves pairs -> 200
	adminReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite/compare-pairs", strings.NewReader(payload))
	adminReq.Header.Set("X-API-Key", "gov-wave-key")
	adminReq.Header.Set("Content-Type", "application/json")
	adminRec := httptest.NewRecorder()
	router.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusOK || !strings.Contains(adminRec.Body.String(), `"saved":true`) || !strings.Contains(adminRec.Body.String(), `"count":2`) {
		t.Fatalf("admin save compare pairs failed: %d %s", adminRec.Code, adminRec.Body.String())
	}

	// 3. GET composite returns saved pairs
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/"+cmpOut.Token, nil))
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), `"id":"p1"`) || !strings.Contains(getRec.Body.String(), `"id":"p2"`) {
		t.Fatalf("composite payload missing saved compare_pairs: %d %s", getRec.Code, getRec.Body.String())
	}

	// 4. Composite module user session can save pairs -> 200
	pw := "SaveCmp!2026"
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register", strings.NewReader(`{"module_token":"`+cmpOut.Token+`","full_name":"Cmp92 User","email":"cmp92@tanbaocorp.vn","password":"`+pw+`"}`)))
	var regOut struct{ PreviewURL string `json:"activation_preview_url"` }
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, regOut.PreviewURL, nil))
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login", strings.NewReader(`{"module_token":"`+cmpOut.Token+`","email":"cmp92@tanbaocorp.vn","password":"`+pw+`"}`)))
	var modCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "axs_mod_session" {
			modCookie = c
		}
	}
	userReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite/compare-pairs", strings.NewReader(payload))
	userReq.AddCookie(modCookie)
	userReq.Header.Set("Content-Type", "application/json")
	userRec := httptest.NewRecorder()
	router.ServeHTTP(userRec, userReq)
	if userRec.Code != http.StatusOK || !strings.Contains(userRec.Body.String(), `"saved":true`) {
		t.Fatalf("module user save compare pairs failed: %d %s", userRec.Code, userRec.Body.String())
	}
}

func TestGUT093_MobileStandaloneLayoutAndPagination(t *testing.T) {
	_, _, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	mvHTML := fetch("/module-view.html")
	for _, needle := range []string{`standalone-actions-status`, `standalone-actions-tools`, `id="compositeMenuToggleBtn"`, `id="compositeSidebarBody"`} {
		if !strings.Contains(mvHTML, needle) {
			t.Fatalf("module-view.html missing %s", needle)
		}
	}

	appCSS := fetch("/css/app.css")
	for _, needle := range []string{`.standalone-main .api-module-pair-grid > .component-chart-card`, `order: -1;`, `.composite-menu-toggle`} {
		if !strings.Contains(appCSS, needle) {
			t.Fatalf("app.css missing %s", needle)
		}
	}

	mvJS := fetch("/js/module-view.js")
	for _, needle := range []string{`const PAGE_SIZE = 5;`, `getPillsPerPage`, `isMobileViewport() ? 6 : PILLS_PER_PAGE`, `getTablePageSize`, `isMobileViewport() ? 3 : PAGE_SIZE`, `canEditCompare`} {
		if !strings.Contains(mvJS, needle) {
			t.Fatalf("module-view.js missing %s", needle)
		}
	}
}

func TestGUT094_CSVImportAndTimeAlignedCompositeCompareExcel(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)

	// 1. Seed a forecast step matching CSV timestamp closely
	projects := store.GetProjects()
	pid := projects[0].ID
	matchTS := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	fTemp, fHum, fPres := 30.0, 55.0, 1000.0
	fLat, fLon := 11.69, 106.84
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps: []domain.ForecastStep{
				{TimeUTC: matchTS, Temperature: &fTemp, Humidity: &fHum, Pressure: &fPres},
				{TimeUTC: matchTS.Add(1 * time.Hour), Temperature: &fTemp, Humidity: &fHum, Pressure: &fPres},
				{TimeUTC: matchTS.Add(2 * time.Hour), Temperature: &fTemp, Humidity: &fHum, Pressure: &fPres},
				{TimeUTC: matchTS.Add(3 * time.Hour), Temperature: &fTemp, Humidity: &fHum, Pressure: &fPres},
			},
		},
	})

	// 2. Import CSV with double-space header + UTF-8 BOM
	csvPayload := "\xEF\xBB\xBF\"Timestamp\",\"Device ID\",\"Atmospheric Temperature (°C)\",\"Average Humidity (%)\",\"Atmospheric Pressure (hPa)\",\"Average Wind Speed  (km/h)\"\n" +
		"\"2026-12-21T09:20:43Z\",\"79DAAFB4\",\"30.60\",\"56.10\",\"998.00\",\"10.50\"\n" +
		"\"2026-12-21T09:03:35Z\",\"79DAAFB4\",\"30.30\",\"55.50\",\"999.00\",\"7.42\"\n"
	impReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/telemetry/import-csv?project_id="+url.QueryEscape(pid), strings.NewReader(csvPayload))
	impReq.Header.Set("X-API-Key", "gov-wave-key")
	impReq.Header.Set("Content-Type", "text/csv")
	impRec := httptest.NewRecorder()
	router.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusOK || !strings.Contains(impRec.Body.String(), `"rows_parsed":2`) || !strings.Contains(impRec.Body.String(), `"readings_inserted":8`) {
		t.Fatalf("CSV import failed: %d %s", impRec.Code, impRec.Body.String())
	}

	// 3. Create composite containing catalog device + forecast
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if len(cat.Devices) == 0 || len(cat.Forecasts) == 0 {
		t.Fatalf("expected catalog device and forecast, got %+v", cat)
	}
	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP94","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	// 4. Time-aligned compare filtered by active metric "temperature"
	cmpListRec := httptest.NewRecorder()
	router.ServeHTTP(cmpListRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&hours=720&page=1&page_size=5", nil))
	if cmpListRec.Code != http.StatusOK {
		t.Fatalf("composite compare expected 200, got %d: %s", cmpListRec.Code, cmpListRec.Body.String())
	}
	var out struct {
		Items []struct {
			MetricA         string `json:"metric_a"`
			DeviceTimeUTC   string `json:"device_time_utc"`
			ForecastTimeUTC string `json:"forecast_time_utc"`
			Missing         bool   `json:"missing"`
		} `json:"items"`
	}
	_ = json.Unmarshal(cmpListRec.Body.Bytes(), &out)
	if len(out.Items) != 1 {
		t.Fatalf("expected exactly 1 matched row per forecast timestamp, got %d: %s", len(out.Items), cmpListRec.Body.String())
	}
	if out.Items[0].MetricA != "temperature" || out.Items[0].Missing || out.Items[0].ForecastTimeUTC != "2026-12-21T09:00:00Z" || out.Items[0].DeviceTimeUTC != "2026-12-21T09:03:35Z" {
		t.Fatalf("expected closest device reading 2026-12-21T09:03:35Z matched to 2026-12-21T09:00:00Z, got %+v", out.Items[0])
	}

	// 5. Export Excel CSV includes UTF-8 BOM, Vietnamese header, and closest reading (30.30, not 30.60)
	expRec := httptest.NewRecorder()
	router.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare/export.csv?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&hours=720", nil))
	body := expRec.Body.String()
	if expRec.Code != http.StatusOK || !strings.HasPrefix(body, "\xEF\xBB\xBF") || !strings.Contains(body, "Thời gian thiết bị (UTC+7)") || !strings.Contains(body, "30.30") || strings.Contains(body, "30.60") {
		t.Fatalf("export CSV failed: code=%d ct=%s head=%q", expRec.Code, expRec.Header().Get("Content-Type"), body[:min(len(body), 160)])
	}

	// 6. Table auto-refresh cadence is 1 minute (60000ms)
	mvJSRec := httptest.NewRecorder()
	router.ServeHTTP(mvJSRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	if !strings.Contains(mvJSRec.Body.String(), "AUTO_POLL_MS = 60000;") || !strings.Contains(mvJSRec.Body.String(), "dedupeRowsByMinute") {
		t.Fatal("module-view.js missing 1-minute AUTO_POLL_MS or dedupeRowsByMinute")
	}
}

func TestGUT095_PerformanceGuardsAndHistoryCap(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	chartsJS := fetch("/js/charts.js")
	for _, tok := range []string{"cv.offsetParent", "getBoundingClientRect()", "elapsed >= 140", "decimatePointsForDraw"} {
		if !strings.Contains(chartsJS, tok) {
			t.Fatalf("charts.js missing performance guard %q", tok)
		}
	}
	appJS := fetch("/js/app.js")
	for _, tok := range []string{"seriesIndex", "dirtyTabs", "historyLoadedForProject", "renderTabByName"} {
		if !strings.Contains(appJS, tok) {
			t.Fatalf("app.js missing performance guard %q", tok)
		}
	}

	// Verify /api/erp/v1/telemetry/history caps each metric series to <= 400 newest points
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID
	base := time.Now().UTC().Add(-600 * time.Minute)
	bulk := make([]domain.TelemetryReading, 0, 520)
	for i := 0; i < 520; i++ {
		v := 20.0 + float64(i)*0.01
		bulk = append(bulk, domain.TelemetryReading{
			DeviceID: devID, Metric: "temperature", Value: &v, Unit: "°C", TimestampUTC: base.Add(time.Duration(i) * time.Minute),
		})
	}
	store.BulkIngestReadings(pid, bulk)

	req := httptest.NewRequest(http.MethodGet, "/api/erp/v1/telemetry/history?project_id="+url.QueryEscape(pid)+"&device_id="+url.QueryEscape(devID)+"&hours=720", nil)
	req.Header.Set("X-API-Key", "gov-wave-key")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("history expected 200, got %d", rec.Code)
	}
	var out struct {
		Data []domain.TelemetryReading `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	tempCount := 0
	for _, r := range out.Data {
		if r.Metric == "temperature" {
			tempCount++
		}
	}
	if tempCount == 0 || tempCount > 400 {
		t.Fatalf("expected temperature series capped to 1..400 points, got %d", tempCount)
	}
}

func TestGUT096_InstantSwitchCacheAbortAndLucian439Skeleton(t *testing.T) {
	_, _, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	skCSS := fetch("/css/skeleton-u439.css")
	for _, tok := range []string{"#439", "u439-sh", "prefers-reduced-motion"} {
		if !strings.Contains(skCSS, tok) {
			t.Fatalf("skeleton-u439.css missing %q", tok)
		}
	}

	mvHTML := fetch("/module-view.html")
	for _, tok := range []string{"skeleton-u439.css", "standalonePairCard", "standalonePairSkeleton"} {
		if !strings.Contains(mvHTML, tok) {
			t.Fatalf("module-view.html missing %q", tok)
		}
	}

	mvJS := fetch("/js/module-view.js")
	for _, tok := range []string{"AbortController", "itemCache", "refreshSeq", "skipBundleRefetch"} {
		if !strings.Contains(mvJS, tok) {
			t.Fatalf("module-view.js missing %q", tok)
		}
	}
	fcStart := strings.Index(mvJS, "function renderForecastView(")
	if fcStart < 0 {
		t.Fatal("module-view.js missing renderForecastView")
	}
	fcEnd := strings.Index(mvJS[fcStart:], "function renderCompositeSidebar(")
	if fcEnd < 0 {
		t.Fatal("module-view.js missing renderCompositeSidebar after renderForecastView")
	}
	if !strings.Contains(mvJS[fcStart:fcStart+fcEnd], `state.lastTableSig = ""`) {
		t.Fatal("renderForecastView must reset state.lastTableSig to prevent stale table on switch")
	}
}

func TestGUT097_DeviceTableMinutePaginationAndCompareHistoryPersistence(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID

	// 1. Seed 12 humidity readings across 6 distinct minutes (2 readings per minute, 10s apart).
	base := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	bulk := make([]domain.TelemetryReading, 0, 12)
	for m := 0; m < 6; m++ {
		for s := 0; s < 2; s++ {
			v := 60.0 + float64(m) + float64(s)*0.5
			bulk = append(bulk, domain.TelemetryReading{
				DeviceID:     devID,
				Metric:       "humidity",
				Value:        &v,
				Unit:         "%",
				TimestampUTC: base.Add(time.Duration(m)*time.Minute + time.Duration(s*10)*time.Second),
			})
		}
	}
	store.BulkIngestReadings(pid, bulk)

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if len(cat.Devices) == 0 || len(cat.Forecasts) == 0 {
		t.Fatalf("expected catalog device & forecast, got %+v", cat)
	}

	devRec := httptest.NewRecorder()
	router.ServeHTTP(devRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?metric=humidity&page=1&page_size=5&hours=720", nil))
	if devRec.Code != http.StatusOK {
		t.Fatalf("device module page 1 failed: %d %s", devRec.Code, devRec.Body.String())
	}
	var devOut struct {
		Table struct {
			Total int                       `json:"total"`
			Rows  []domain.TelemetryReading `json:"rows"`
		} `json:"table"`
	}
	_ = json.Unmarshal(devRec.Body.Bytes(), &devOut)
	if devOut.Table.Total != 6 || len(devOut.Table.Rows) != 5 {
		t.Fatalf("expected 5 minute-deduped rows on page 1 (total 6), got len=%d total=%d", len(devOut.Table.Rows), devOut.Table.Total)
	}
	if !devOut.Table.Rows[0].TimestampUTC.After(devOut.Table.Rows[4].TimestampUTC) {
		t.Fatalf("expected newest-first order on page 1, got first=%s last=%s", devOut.Table.Rows[0].TimestampUTC, devOut.Table.Rows[4].TimestampUTC)
	}

	devRec2 := httptest.NewRecorder()
	router.ServeHTTP(devRec2, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?metric=humidity&page=2&page_size=5&hours=720", nil))
	var devOut2 struct {
		Table struct {
			Rows []domain.TelemetryReading `json:"rows"`
		} `json:"table"`
	}
	_ = json.Unmarshal(devRec2.Body.Bytes(), &devOut2)
	if len(devOut2.Table.Rows) != 1 {
		t.Fatalf("expected 1 row on page 2, got %d", len(devOut2.Table.Rows))
	}

	// 2. Persist composite comparison history across rolling forecast updates & export ALL stored rows.
	t1FC := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	t2FC := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	vT1Dev, vT2Dev := 29.5, 31.2
	vT1FC, vT2FC := 29.0, 30.0
	fLat, fLon := 11.69, 106.84
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "temperature", Value: &vT1Dev, Unit: "°C", TimestampUTC: t1FC.Add(3 * time.Minute)},
		{DeviceID: devID, Metric: "temperature", Value: &vT2Dev, Unit: "°C", TimestampUTC: t2FC.Add(2 * time.Minute)},
	})
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps:    []domain.ForecastStep{{TimeUTC: t1FC, Temperature: &vT1FC}},
		},
	})

	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP97","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	// First compare persists T1 (09:00Z).
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&hours=720", nil))
	if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), "2026-12-21T09:00:00Z") {
		t.Fatalf("first compare did not persist T1: %d %s", rec1.Code, rec1.Body.String())
	}

	// Replace forecast with only T2 (12:00Z); T1 must still be exported from DB history.
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps:    []domain.ForecastStep{{TimeUTC: t2FC, Temperature: &vT2FC}},
		},
	})

	expRec := httptest.NewRecorder()
	router.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare/export.csv?token="+url.QueryEscape(cmpOut.Token)+"&metric=all&hours=720", nil))
	csvBody := expRec.Body.String()
	if expRec.Code != http.StatusOK || !strings.Contains(csvBody, "21/12/2026 16:00") || !strings.Contains(csvBody, "21/12/2026 19:00") {
		t.Fatalf("expected export CSV to include both historical T1 (16:00 UTC+7) and new T2 (19:00 UTC+7), got code=%d body=%s", expRec.Code, csvBody)
	}
}

func TestGUT098_VietnameseWindOrderAndChartTouchLightbox(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	iconsJS := fetch("/js/icons.js")
	for _, tok := range []string{
		"info.labelVi",
		"sortMetrics",
		"rainfall_last_24hrs",
		"rainfall_total",
		"wind_direction",
		"wind_gust",
		"wind_speed",
		"atmos_pressure",
		"msl_pressure",
		"dew_point",
		"solar_radiation",
		"uv_index",
		"delta_t",
		"signal_strength_dbm",
		"battery_pct",
	} {
		if !strings.Contains(iconsJS, tok) {
			t.Fatalf("icons.js missing %q", tok)
		}
	}

	chartsJS := fetch("/js/charts.js")
	if strings.Contains(chartsJS, "color:${theme.accent}") {
		t.Fatal("charts.js still has undefined theme.accent in hover tooltip")
	}
	for _, tok := range []string{"ev.touches.length === 2", "isTouchScrubbing", "Math.min(620"} {
		if !strings.Contains(chartsJS, tok) {
			t.Fatalf("charts.js missing %q", tok)
		}
	}

	chartsCSS := fetch("/css/charts-interactive.css")
	for _, tok := range []string{"width: min(1440px, 95vw);", "touch-action: none;"} {
		if !strings.Contains(chartsCSS, tok) {
			t.Fatalf("charts-interactive.css missing %q", tok)
		}
	}

	// Verify backend returns available_metrics in canonical 3-page order.
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID
	ts := time.Now().UTC().Add(-5 * time.Minute)
	v := 10.0
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "battery_pct", Value: &v, Unit: "%", TimestampUTC: ts},
		{DeviceID: devID, Metric: "temperature", Value: &v, Unit: "°C", TimestampUTC: ts},
		{DeviceID: devID, Metric: "wind_direction", Value: &v, Unit: "deg", TimestampUTC: ts},
		{DeviceID: devID, Metric: "humidity", Value: &v, Unit: "%", TimestampUTC: ts},
	})
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct{ Token string `json:"token"` } `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	devRec := httptest.NewRecorder()
	router.ServeHTTP(devRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?hours=24", nil))
	var devOut struct {
		AvailableMetrics []string `json:"available_metrics"`
	}
	_ = json.Unmarshal(devRec.Body.Bytes(), &devOut)
	if len(devOut.AvailableMetrics) < 4 {
		t.Fatalf("expected at least 4 metrics, got %v", devOut.AvailableMetrics)
	}
	if devOut.AvailableMetrics[0] != "temperature" || devOut.AvailableMetrics[len(devOut.AvailableMetrics)-1] != "battery_pct" {
		t.Fatalf("expected temperature first and battery_pct last, got %v", devOut.AvailableMetrics)
	}
}
