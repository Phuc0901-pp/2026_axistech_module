package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func TestGUT068_MobileApiIsoPageAndCanvasViewportClamp(t *testing.T) {
	router, _ := setupTestRouter(t)

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", cssRec.Code)
	}
	css := cssRec.Body.String()
	for _, tok := range []string{
		"minmax(0, 1fr)",
		"minmax(0, 1.15fr)",
		"width: 100%; max-width: 100%; overflow-x: clip;",
		"max-width: 100%; min-width: 0; overflow: hidden;",
	} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing viewport clamp rule %q", tok)
		}
	}

	chartRec := httptest.NewRecorder()
	router.ServeHTTP(chartRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	if chartRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/charts.js, got %d", chartRec.Code)
	}
	chartJS := chartRec.Body.String()
	for _, tok := range []string{"viewportCap", "canvas.style.maxWidth"} {
		if !strings.Contains(chartJS, tok) {
			t.Fatalf("charts.js missing canvas viewport clamp token %q", tok)
		}
	}
}

func TestGUT069_AutoCacheBustingVersionEndpointAndAutoReload(t *testing.T) {
	router, _ := setupTestRouter(t)

	verRec := httptest.NewRecorder()
	router.ServeHTTP(verRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/version", nil))
	if verRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/erp/v1/version, got %d", verRec.Code)
	}
	if !strings.Contains(verRec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("version endpoint missing no-store Cache-Control: %q", verRec.Header().Get("Cache-Control"))
	}
	var verPayload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(verRec.Body.Bytes(), &verPayload); err != nil || len(verPayload.Version) != 12 {
		t.Fatalf("expected 12-char version hash in /api/erp/v1/version, got %q (err=%v)", verPayload.Version, err)
	}

	for _, pagePath := range []string{"/", "/login", "/tbsgagtech/v1/modules/devices/demo"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pagePath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", pagePath, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s missing Cache-Control no-store, got %q", pagePath, rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("X-App-Version") != verPayload.Version {
			t.Fatalf("%s X-App-Version mismatch: got %q want %q", pagePath, rec.Header().Get("X-App-Version"), verPayload.Version)
		}
		html := rec.Body.String()
		metaNeedle := `<meta name="app-build-version" content="` + verPayload.Version + `"`
		if !strings.Contains(html, metaNeedle) {
			t.Fatalf("%s missing meta %s", pagePath, metaNeedle)
		}
		if !strings.Contains(html, "?v="+verPayload.Version) {
			t.Fatalf("%s missing ?v=%s query on local assets", pagePath, verPayload.Version)
		}
	}

	vCSS := httptest.NewRecorder()
	router.ServeHTTP(vCSS, httptest.NewRequest(http.MethodGet, "/css/app.css?v="+verPayload.Version, nil))
	if vCSS.Code != http.StatusOK || !strings.Contains(vCSS.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("versioned CSS missing immutable Cache-Control: code=%d cc=%q", vCSS.Code, vCSS.Header().Get("Cache-Control"))
	}

	rawCSS := httptest.NewRecorder()
	router.ServeHTTP(rawCSS, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if rawCSS.Code != http.StatusOK || !strings.Contains(rawCSS.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("unversioned CSS missing no-cache Cache-Control: code=%d cc=%q", rawCSS.Code, rawCSS.Header().Get("Cache-Control"))
	}

	guardRec := httptest.NewRecorder()
	router.ServeHTTP(guardRec, httptest.NewRequest(http.MethodGet, "/js/ui-guard.js", nil))
	guardJS := guardRec.Body.String()
	for _, tok := range []string{"/api/erp/v1/version", "visibilitychange", "pageshow", "location.reload"} {
		if !strings.Contains(guardJS, tok) {
			t.Fatalf("ui-guard.js missing auto-reload hook %q", tok)
		}
	}
}

func TestGUT070_TokenManualResetAndTTLAutoRotation(t *testing.T) {
	router, _ := setupTestRouter(t)

	polRec := httptest.NewRecorder()
	router.ServeHTTP(polRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/tokens/policy", nil))
	if polRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/erp/v1/tokens/policy, got %d: %s", polRec.Code, polRec.Body.String())
	}
	var polResp struct {
		Policy struct {
			Generation        int  `json:"generation"`
			TTLDays           int  `json:"ttl_days"`
			AutoRotateEnabled bool `json:"auto_rotate_enabled"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(polRec.Body.Bytes(), &polResp); err != nil {
		t.Fatalf("decode policy failed: %v", err)
	}
	if polResp.Policy.TTLDays != 7 || !polResp.Policy.AutoRotateEnabled || polResp.Policy.Generation < 1 {
		t.Fatalf("unexpected default token policy: %+v", polResp.Policy)
	}
	initGen := polResp.Policy.Generation

	fetchFirstDeviceToken := func() string {
		catRec := httptest.NewRecorder()
		router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
		if catRec.Code != http.StatusOK {
			t.Fatalf("catalog failed: %d %s", catRec.Code, catRec.Body.String())
		}
		var cat struct {
			Devices []struct {
				Token string `json:"token"`
			} `json:"devices"`
		}
		if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
			t.Fatalf("unexpected catalog response: err=%v body=%s", err, catRec.Body.String())
		}
		return cat.Devices[0].Token
	}

	oldTok := fetchFirstDeviceToken()
	oldValidRec := httptest.NewRecorder()
	router.ServeHTTP(oldValidRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+oldTok, nil))
	if oldValidRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for old token before rotation, got %d: %s", oldValidRec.Code, oldValidRec.Body.String())
	}

	rotReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"GUT070 manual reset"}`))
	rotReq.Header.Set("Content-Type", "application/json")
	rotRec := httptest.NewRecorder()
	router.ServeHTTP(rotRec, rotReq)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/erp/v1/tokens/rotate, got %d: %s", rotRec.Code, rotRec.Body.String())
	}
	var rotResp struct {
		Policy struct {
			Generation int `json:"generation"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(rotRec.Body.Bytes(), &rotResp); err != nil {
		t.Fatalf("decode rotate response failed: %v", err)
	}
	if rotResp.Policy.Generation != initGen+1 {
		t.Fatalf("expected generation %d after rotate, got %d", initGen+1, rotResp.Policy.Generation)
	}

	oldRejectedRec := httptest.NewRecorder()
	router.ServeHTTP(oldRejectedRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+oldTok, nil))
	if oldRejectedRec.Code != http.StatusBadRequest && oldRejectedRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 400/401 for old token after rotation, got %d: %s", oldRejectedRec.Code, oldRejectedRec.Body.String())
	}
	if !strings.Contains(oldRejectedRec.Body.String(), "INVALID_RESOURCE_TOKEN") {
		t.Fatalf("expected INVALID_RESOURCE_TOKEN error code, got %s", oldRejectedRec.Body.String())
	}

	newTok := fetchFirstDeviceToken()
	if newTok == oldTok {
		t.Fatalf("expected rotated device token to differ from old token %q", oldTok)
	}
	newValidRec := httptest.NewRecorder()
	router.ServeHTTP(newValidRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+newTok, nil))
	if newValidRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for new rotated token, got %d: %s", newValidRec.Code, newValidRec.Body.String())
	}

	updReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/policy", strings.NewReader(`{"ttl_days":30,"auto_rotate_enabled":true}`))
	updReq.Header.Set("Content-Type", "application/json")
	updRec := httptest.NewRecorder()
	router.ServeHTTP(updRec, updReq)
	if updRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/erp/v1/tokens/policy, got %d: %s", updRec.Code, updRec.Body.String())
	}
	var updResp struct {
		Policy struct {
			TTLDays           int  `json:"ttl_days"`
			AutoRotateEnabled bool `json:"auto_rotate_enabled"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(updRec.Body.Bytes(), &updResp); err != nil {
		t.Fatalf("decode updated policy failed: %v", err)
	}
	if updResp.Policy.TTLDays != 30 || !updResp.Policy.AutoRotateEnabled {
		t.Fatalf("expected ttl_days=30 and auto_rotate_enabled=true, got %+v", updResp.Policy)
	}
}

func TestGUT071_APIAccessTrackingHybridMACIPAndCounts(t *testing.T) {
	router, _ := setupTestRouter(t)

	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
	var cat struct {
		Devices []struct {
			Token string `json:"token"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
		t.Fatalf("catalog decode failed: %v %s", err, catRec.Body.String())
	}
	tok := cat.Devices[0].Token
	iphoneUA := "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"

	hitWithHeaders := func(path, mac, ip, ua string, wantCode int) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if mac != "" {
			req.Header.Set("X-Device-MAC", mac)
		}
		if ip != "" {
			req.Header.Set("X-Forwarded-For", ip)
		}
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != wantCode {
			t.Fatalf("GET %s expected %d, got %d: %s", path, wantCode, rec.Code, rec.Body.String())
		}
	}

	hitWithHeaders("/tbsgagtech/v1/modules/devices/"+tok, "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusOK)
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/"+tok, "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusOK)
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/"+tok, "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusOK)
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/dev_invalid", "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusBadRequest)

	sumRec := httptest.NewRecorder()
	router.ServeHTTP(sumRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
	if sumRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for access summary, got %d", sumRec.Code)
	}
	var sum service.AccessSummary
	if err := json.Unmarshal(sumRec.Body.Bytes(), &sum); err != nil {
		t.Fatalf("decode access summary failed: %v", err)
	}
	var macDev *service.AccessDeviceRecord
	for i := range sum.Devices {
		if sum.Devices[i].MACAddress == "AA:BB:CC:DD:EE:01" {
			macDev = &sum.Devices[i]
			break
		}
	}
	if macDev == nil {
		t.Fatalf("expected normalized MAC AA:BB:CC:DD:EE:01 in access summary, got %+v", sum.Devices)
	}
	if macDev.MACSource != "HEADER_X_DEVICE_MAC" ||
		macDev.ClientIP != "203.0.113.10" ||
		macDev.AccessCount != 4 ||
		macDev.PageHits != 1 ||
		macDev.APIHits != 3 ||
		macDev.DeniedHits != 1 ||
		!strings.HasPrefix(macDev.DeviceFingerprint, "FP-") ||
		len(macDev.DeviceFingerprint) <= 3 {
		t.Fatalf("unexpected MAC device tracking record: %+v", *macDev)
	}

	// Fallback fingerprint tracking without X-Device-MAC
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/"+tok, "", "198.51.100.77", "Windows NT 10.0 Chrome/125.0", http.StatusOK)

	sumRec2 := httptest.NewRecorder()
	router.ServeHTTP(sumRec2, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
	if sumRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for second access summary, got %d", sumRec2.Code)
	}
	var sum2 service.AccessSummary
	if err := json.Unmarshal(sumRec2.Body.Bytes(), &sum2); err != nil {
		t.Fatalf("decode second access summary failed: %v", err)
	}
	var fpDev *service.AccessDeviceRecord
	for i := range sum2.Devices {
		if sum2.Devices[i].ClientIP == "198.51.100.77" {
			fpDev = &sum2.Devices[i]
			break
		}
	}
	if fpDev == nil {
		t.Fatalf("expected fallback device with IP 198.51.100.77, got %+v", sum2.Devices)
	}
	if fpDev.MACSource != "INTERNET_FINGERPRINT" || !strings.HasPrefix(fpDev.DeviceFingerprint, "FP-") || fpDev.AccessCount != 1 {
		t.Fatalf("unexpected fallback fingerprint device record: %+v", *fpDev)
	}
}

func TestGUT072_DailyEmailReport0700DryRunAndPreview(t *testing.T) {
	router, _ := setupTestRouter(t)

	getRec1 := httptest.NewRecorder()
	router.ServeHTTP(getRec1, httptest.NewRequest(http.MethodGet, "/api/erp/v1/reports/daily", nil))
	if getRec1.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/erp/v1/reports/daily, got %d", getRec1.Code)
	}
	var daily1 struct {
		Mode           string                      `json:"mode"`
		RecipientEmail string                      `json:"recipient_email"`
		ScheduleVN     string                      `json:"schedule_vn"`
		Reports        []service.EmailReportRecord `json:"reports"`
	}
	if err := json.Unmarshal(getRec1.Body.Bytes(), &daily1); err != nil {
		t.Fatalf("decode daily reports failed: %v", err)
	}
	if daily1.Mode != "DRY_RUN_PREVIEW" || daily1.RecipientEmail != "phphuc0539@gmail.com" || daily1.ScheduleVN != "07:00 UTC+7" {
		t.Fatalf("unexpected daily report config: %+v", daily1)
	}

	// Generate access traffic containing XSS payloads in User-Agent and X-Forwarded-For
	xssReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_invalid", nil)
	xssReq.Header.Set("User-Agent", `<script>alert("ua-xss")</script>`)
	xssReq.Header.Set("X-Forwarded-For", `203.0.113.55<script>alert("ip-xss")</script>`)
	xssRec := httptest.NewRecorder()
	router.ServeHTTP(xssRec, xssReq)
	if xssRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid token, got %d", xssRec.Code)
	}

	sendRec := httptest.NewRecorder()
	router.ServeHTTP(sendRec, httptest.NewRequest(http.MethodPost, "/api/erp/v1/reports/send-now", nil))
	if sendRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/erp/v1/reports/send-now, got %d: %s", sendRec.Code, sendRec.Body.String())
	}
	var sendResp struct {
		OK     bool                      `json:"ok"`
		Mode   string                    `json:"mode"`
		Report service.EmailReportRecord `json:"report"`
	}
	if err := json.Unmarshal(sendRec.Body.Bytes(), &sendResp); err != nil {
		t.Fatalf("decode send-now response failed: %v", err)
	}
	if !sendResp.OK || sendResp.Report.DeliveryMode != "DRY_RUN_PREVIEW" || sendResp.Report.RecipientEmail != "phphuc0539@gmail.com" {
		t.Fatalf("unexpected send-now report metadata: %+v", sendResp)
	}
	bodyHTML := sendResp.Report.BodyHTML
	if strings.TrimSpace(bodyHTML) == "" || !strings.Contains(bodyHTML, "Tổng lượt (24h)") {
		t.Fatalf("expected non-empty body_html with summary metrics, got %q", bodyHTML)
	}
	if strings.Contains(bodyHTML, "<script>") {
		t.Fatalf("raw <script> tag must be escaped in daily report body_html: %s", bodyHTML)
	}
	if !strings.Contains(bodyHTML, "&lt;script&gt;") {
		t.Fatalf("expected escaped &lt;script&gt; in body_html from client metadata")
	}

	getRec2 := httptest.NewRecorder()
	router.ServeHTTP(getRec2, httptest.NewRequest(http.MethodGet, "/api/erp/v1/reports/daily", nil))
	if getRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for second GET /api/erp/v1/reports/daily, got %d", getRec2.Code)
	}
	var daily2 struct {
		Reports []service.EmailReportRecord `json:"reports"`
	}
	if err := json.Unmarshal(getRec2.Body.Bytes(), &daily2); err != nil {
		t.Fatalf("decode second daily reports failed: %v", err)
	}
	if len(daily2.Reports) < 1 {
		t.Fatalf("expected at least 1 report in reports list, got %d", len(daily2.Reports))
	}
}

func TestGUT073_Phase2UIControlsMobileCardsAndSessionAuth(t *testing.T) {
	router, _ := setupTestRouter(t)

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	html := indexRec.Body.String()
	for _, tok := range []string{
		"tokenTtlSelect",
		"saveTokenPolicyBtn",
		"rotateTokenNowBtn",
		"quickRotateTokenBtn",
		"accessDevicesBody",
		"accessLogsBody",
		"sendDailyReportBtn",
		"dailyReportPreviewFrame",
		`sandbox=""`,
		"mobile-cards",
	} {
		if !strings.Contains(html, tok) {
			t.Fatalf("index.html missing Phase 2 UI element %q", tok)
		}
	}
	if strings.Contains(strings.ToLower(html), "onclick=") {
		t.Fatalf("index.html must not contain inline onclick= handlers")
	}

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", cssRec.Code)
	}
	css := cssRec.Body.String()
	for _, tok := range []string{".data-table.mobile-cards", ".report-preview-frame", ".phase2-controls-row", "@media (max-width: 768px)"} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing Phase 2 mobile card / preview rule %q", tok)
		}
	}

	jsRec := httptest.NewRecorder()
	router.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if jsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/app.js, got %d", jsRec.Code)
	}
	appJS := jsRec.Body.String()
	for _, tok := range []string{
		"tokenTtlSelect",
		"saveTokenPolicyBtn",
		"rotateTokenNowBtn",
		"quickRotateTokenBtn",
		"accessDevicesBody",
		"accessLogsBody",
		"sendDailyReportBtn",
		"dailyReportPreviewFrame",
	} {
		if !strings.Contains(appJS, tok) {
			t.Fatalf("app.js missing Phase 2 control binding %q", tok)
		}
	}
	if strings.Contains(strings.ToLower(appJS), "onclick=") {
		t.Fatalf("app.js must not contain inline onclick= handlers")
	}

	// Session auth bypass for RequireAPIKey=true mutations
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gut073-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	if err := h.auth.RegisterUser("gut073admin@tanbaocorp.vn", "GUT073 Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatal(err)
	}
	secRouter := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "secret",
	})

	unauthRec := httptest.NewRecorder()
	secRouter.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"unauth"}`)))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated POST /api/erp/v1/tokens/rotate, got %d", unauthRec.Code)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"gut073admin@tanbaocorp.vn","password":"AdminPass!2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	secRouter.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK || len(loginRec.Result().Cookies()) == 0 {
		t.Fatalf("expected 200 and session cookie from /api/auth/login, got %d %s", loginRec.Code, loginRec.Body.String())
	}

	authRotReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"session-auth"}`))
	authRotReq.Header.Set("Content-Type", "application/json")
	authRotReq.AddCookie(loginRec.Result().Cookies()[0])
	authRotRec := httptest.NewRecorder()
	secRouter.ServeHTTP(authRotRec, authRotReq)
	if authRotRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for session-authenticated POST /api/erp/v1/tokens/rotate, got %d: %s", authRotRec.Code, authRotRec.Body.String())
	}
}

func TestGUT074_AccessMonitorPaginationUIContracts(t *testing.T) {
	router, _ := setupTestRouter(t)

	// 1. Verify index.html & security headers
	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	if indexRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", indexRec.Header().Get("X-Content-Type-Options"))
	}
	if indexRec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("expected X-Frame-Options=DENY, got %q", indexRec.Header().Get("X-Frame-Options"))
	}
	csp := indexRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("expected strict CSP script-src 'self', got %q", csp)
	}
	html := indexRec.Body.String()
	for _, tok := range []string{
		`id="accessDevicesBody"`,
		`id="accessDevicesPagination"`,
		`id="accessLogsBody"`,
		`id="accessLogsPagination"`,
		"table-pagination",
		"mobile-cards",
	} {
		if !strings.Contains(html, tok) {
			t.Fatalf("index.html missing Access Monitor pagination/layout token %q", tok)
		}
	}
	if strings.Contains(strings.ToLower(html), "onclick=") {
		t.Fatalf("index.html must not contain inline onclick= attributes (CSP violation)")
	}

	// 2. Verify /css/app.css rules
	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", cssRec.Code)
	}
	css := cssRec.Body.String()
	for _, tok := range []string{".table-pagination", ".page-controls", ".page-btn", ".data-table.mobile-cards"} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing required pagination/mobile-card rule %q", tok)
		}
	}

	// 3. Verify /js/app.js pagination contracts & XSS/CSP compliance
	jsRec := httptest.NewRecorder()
	router.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if jsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/app.js, got %d", jsRec.Code)
	}
	appJS := jsRec.Body.String()

	if !strings.Contains(appJS, "const PAGE_SIZE = 5;") {
		t.Fatalf("app.js must preserve const PAGE_SIZE = 5;")
	}
	if !strings.Contains(appJS, "const ACCESS_PAGE_SIZE = 5;") {
		t.Fatalf("app.js must define const ACCESS_PAGE_SIZE = 5;")
	}
	if !strings.Contains(appJS, "accessFetchSeq") {
		t.Fatalf("app.js must guard concurrent Access Monitoring fetches with accessFetchSeq")
	}
	if strings.Contains(appJS, "20 records/page") {
		t.Fatalf("app.js must not hardcode '20 records/page' in renderTablePagination")
	}
	if !strings.Contains(appJS, "${pageSize} records/page") {
		t.Fatalf("app.js renderTablePagination empty state must use ${pageSize} records/page")
	}
	if strings.Contains(strings.ToLower(appJS), "onclick=") {
		t.Fatalf("app.js must not contain inline onclick= attributes (CSP compliance)")
	}

	// Verify buildAccessSummaryUrl passes all 4 query params
	buildIdx := strings.Index(appJS, "function buildAccessSummaryUrl()")
	if buildIdx < 0 {
		t.Fatal("app.js missing function buildAccessSummaryUrl()")
	}
	buildEnd := strings.Index(appJS[buildIdx:], "function renderAccessMonitor")
	if buildEnd < 0 {
		t.Fatal("app.js missing function renderAccessMonitor")
	}
	buildBlock := appJS[buildIdx : buildIdx+buildEnd]
	for _, param := range []string{"devices_page=", "devices_page_size=", "logs_page=", "logs_page_size="} {
		if !strings.Contains(buildBlock, param) {
			t.Fatalf("buildAccessSummaryUrl missing query parameter %q", param)
		}
	}

	// Verify renderAccessMonitor preserves escapeHtml(, data-label=, and wires both pagination containers
	renderStart := strings.Index(appJS, "function renderAccessMonitor")
	renderEnd := strings.Index(appJS[renderStart:], "function renderDailyReports")
	if renderStart < 0 || renderEnd < 0 {
		t.Fatal("unable to locate renderAccessMonitor block in app.js")
	}
	renderBlock := appJS[renderStart : renderStart+renderEnd]
	for _, tok := range []string{
		"accessDevicesPagination",
		"accessLogsPagination",
		"ACCESS_PAGE_SIZE",
		"escapeHtml(",
		"data-label=",
	} {
		if !strings.Contains(renderBlock, tok) {
			t.Fatalf("renderAccessMonitor missing required contract token %q", tok)
		}
	}
}

type hoursSpyBridge struct {
	apiTestBridge
	requestedHours []int
}

func (b *hoursSpyBridge) FetchTelemetryHistory(ctx context.Context, pid, did string, hours int, cid string) ([]domain.TelemetryReading, error) {
	b.requestedHours = append(b.requestedHours, hours)
	return b.apiTestBridge.FetchTelemetryHistory(ctx, pid, did, hours, cid)
}

func TestDeviceModuleHoursQueryForwardingAndClamp(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	spy := &hoursSpyBridge{}
	svc := service.NewERPService(store, spy, hub, log)
	if err := svc.SyncOnce(context.Background(), "cid-hours"); err != nil {
		t.Fatalf("SyncOnce failed: %v", err)
	}
	h := NewHandler(svc, store, hub, log)
	router := NewRouter(h, log)

	tok, err := h.tokens.EncodeDeviceToken("p1", "d1")
	if err != nil {
		t.Fatalf("EncodeDeviceToken failed: %v", err)
	}
	baseURL := "/api/tbsgagtech/v1/modules/devices/" + tok

	cases := []struct {
		query string
		want  int
	}{
		{"", 24},
		{"?hours=168", 168},
		{"?hours=720", 720},
		{"?hours=9999", 720},
		{"?hours=-5", 24},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, baseURL+tc.query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", baseURL+tc.query, rec.Code, rec.Body.String())
		}
	}
	if len(spy.requestedHours) != len(cases) {
		t.Fatalf("expected %d bridge calls, got %d", len(cases), len(spy.requestedHours))
	}
	for i, tc := range cases {
		if spy.requestedHours[i] != tc.want {
			t.Fatalf("case %q: expected hours=%d forwarded to service/bridge, got %d", tc.query, tc.want, spy.requestedHours[i])
		}
	}
}
