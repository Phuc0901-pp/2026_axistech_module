package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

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

func TestGUT099_AllSourceFilesUnder800Lines(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", "..", "..", ".."))
	skipDirs := map[string]bool{
		".git": true, ".venv": true, ".gocache": true, ".gopath": true,
		"vendor": true, "__pycache__": true, "node_modules": true,
	}
	checkExts := map[string]bool{
		".go": true, ".js": true, ".css": true, ".py": true, ".html": true, ".sql": true,
	}
	var offenders []string
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !checkExts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		lines := bytes.Count(raw, []byte{'\n'})
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			lines++
		}
		if lines > 800 {
			rel, _ := filepath.Rel(repoRoot, path)
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo root failed: %v", err)
	}
	if len(offenders) > 0 {
		t.Fatalf("source files exceeding 800 lines: %v", offenders)
	}

	_, _, router := newGovWaveTestEnv(t)
	for _, route := range []string{"/", "/js/app.js", "/js/charts.js", "/js/module-view.js", "/css/app.css", "/img/logo.png"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s expected 200 non-empty bundled asset, got code=%d len=%d", route, rec.Code, rec.Body.Len())
		}
	}
	mvRec := httptest.NewRecorder()
	router.ServeHTTP(mvRec, httptest.NewRequest(http.MethodGet, "/module-view.html", nil))
	mvHTML := mvRec.Body.String()
	if mvRec.Code != http.StatusOK || !strings.Contains(mvHTML, "standalone-logo-img") || !strings.Contains(mvHTML, "standalone-auth-logo") || !strings.Contains(mvHTML, "standalone-brand-sep") {
		t.Fatalf("module-view.html missing clean brand header classes (code=%d)", mvRec.Code)
	}
	mvJSRec := httptest.NewRecorder()
	router.ServeHTTP(mvJSRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	mvJS := mvJSRec.Body.String()
	if strings.Contains(mvJS, "· Batt:") || strings.Contains(mvJS, "· RSSI:") {
		t.Fatal("module-view.js must not show Batt or RSSI inside standalone header subtitle")
	}
}

func TestGUT100_TableSortingServerAndClient(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID
	t0 := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	v1, v2, v3 := 25.0, 35.0, 29.0
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "temperature", Value: &v1, Unit: "°C", TimestampUTC: t0},
		{DeviceID: devID, Metric: "temperature", Value: &v2, Unit: "°C", TimestampUTC: t0.Add(1 * time.Hour)},
		{DeviceID: devID, Metric: "temperature", Value: &v3, Unit: "°C", TimestampUTC: t0.Add(2 * time.Hour)},
	})
	fLat, fLon := 11.69, 106.84
	f1, f2 := 26.0, 30.0
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps: []domain.ForecastStep{
				{TimeUTC: t0, Temperature: &f1},
				{TimeUTC: t0.Add(1 * time.Hour), Temperature: &f2},
			},
		},
	})

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)

	// 1. Device module sort_by=value asc/desc
	for _, tc := range []struct {
		dir  string
		want float64
	}{{"asc", 25.0}, {"desc", 35.0}} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?metric=temperature&sort_by=value&sort_dir="+tc.dir+"&hours=720", nil))
		var out struct {
			Table struct {
				Rows []domain.TelemetryReading `json:"rows"`
			} `json:"table"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Table.Rows) < 3 || out.Table.Rows[0].Value == nil || *out.Table.Rows[0].Value != tc.want {
			t.Fatalf("device sort_by=value %s want first=%v, got %+v", tc.dir, tc.want, out.Table.Rows)
		}
	}

	// 2. Forecast module sort_by=time asc/desc
	fcAsc := httptest.NewRecorder()
	router.ServeHTTP(fcAsc, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/"+url.PathEscape(cat.Forecasts[0].Token)+"?metric=temperature&sort_by=time&sort_dir=asc", nil))
	var fcOut struct {
		Table struct {
			Rows []struct {
				TimeUTC string `json:"time_utc"`
			} `json:"rows"`
		} `json:"table"`
	}
	_ = json.Unmarshal(fcAsc.Body.Bytes(), &fcOut)
	if len(fcOut.Table.Rows) < 2 || fcOut.Table.Rows[0].TimeUTC > fcOut.Table.Rows[1].TimeUTC {
		t.Fatalf("forecast sort_by=time asc failed: %+v", fcOut.Table.Rows)
	}

	// 3. Composite compare sort_by=pct desc
	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP100","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)
	cmpList := httptest.NewRecorder()
	router.ServeHTTP(cmpList, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&sort_by=pct&sort_dir=desc", nil))
	var cOut struct {
		Items []struct {
			PctDiff float64 `json:"pct_diff"`
		} `json:"items"`
	}
	_ = json.Unmarshal(cmpList.Body.Bytes(), &cOut)
	if len(cOut.Items) < 2 || cOut.Items[0].PctDiff < cOut.Items[1].PctDiff {
		t.Fatalf("composite compare sort_by=pct desc failed: %+v", cOut.Items)
	}

	// 4. Frontend sort helper & CSS
	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if !strings.Contains(iconsRec.Body.String(), "ERPTableSort") || !strings.Contains(cssRec.Body.String(), ".sortable-th") {
		t.Fatal("missing ERPTableSort in icons.js or .sortable-th in app.css")
	}
}
