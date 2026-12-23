package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func TestGUT052_StandaloneISOPageStripsAllERPChrome(t *testing.T) {
	router, _ := setupTestRouter(t)
	for _, path := range []string{
		"/tbsgagtech/v1/modules/devices/dev_sample_token",
		"/tbsgagtech/v1/modules/forecast/fcp_sample_token",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for standalone module page %s, got %d", path, rec.Code)
		}
		html := rec.Body.String()
		for _, forbidden := range []string{`class="sidebar"`, `id="projectSelect"`, `id="quickSearchBtn"`, `Security &amp; Audit Trail`, `id="apiModuleDeviceSelect"`} {
			if strings.Contains(html, forbidden) {
				t.Fatalf("standalone page %s must strip ERP chrome element %s", path, forbidden)
			}
		}
		for _, required := range []string{`id="standaloneMap"`, `id="standaloneTableBody"`, `id="standaloneChartCanvas"`, `id="standaloneLiveBadge"`, `/js/module-view.js`} {
			if !strings.Contains(html, required) {
				t.Fatalf("standalone page %s missing core module element %s", path, required)
			}
		}
	}
}

func TestGUT053_StandaloneModuleJSLeastPrivilegeAndAutoSync(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("failed loading /js/module-view.js: %d", rec.Code)
	}
	js := rec.Body.String()
	for _, required := range []string{`/api/tbsgagtech/v1/modules/`, `EventSource("/api/erp/v1/events")`, `setInterval`, `PAGE_SIZE = 5`, `sync_update`} {
		if !strings.Contains(js, required) {
			t.Fatalf("module-view.js missing required isolated auto-sync contract %q", required)
		}
	}
	for _, forbidden := range []string{`/api/erp/v1/projects`, `/api/erp/v1/audit`, `/api/erp/v1/dashboard`, `/api/erp/v1/incidents`} {
		if strings.Contains(js, forbidden) {
			t.Fatalf("module-view.js violates least privilege by referencing %q", forbidden)
		}
	}
}

func TestGUT054_PortableDeviceModuleAvailableMetricsAndFilter(t *testing.T) {
	router, _ := setupTestRouter(t)
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
	var cat struct {
		Devices []struct {
			APIURL string `json:"api_url"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
		t.Fatalf("catalog missing devices: %s", catRec.Body.String())
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, cat.Devices[0].APIURL+"?metric=temperature&page=1&page_size=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("device module query failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, tok := range []string{`"available_metrics":["temperature"]`, `"power_state"`, `"geolocation"`, `"page_size":10`, `"metric":"temperature"`} {
		if !strings.Contains(body, tok) {
			t.Fatalf("device module response missing %s: %s", tok, body)
		}
	}
}

func TestGUT055_StandaloneIsolationAndAdminRoutesIntact(t *testing.T) {
	router, _ := setupTestRouter(t)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/fcp_corrupted_sig", nil))
	if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "INVALID_RESOURCE_TOKEN") {
		t.Fatalf("expected 400 INVALID_RESOURCE_TOKEN on forged forecast token, got %d %s", badRec.Code, badRec.Body.String())
	}

	adminRec := httptest.NewRecorder()
	router.ServeHTTP(adminRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/compliance/audit", nil))
	if adminRec.Code != http.StatusOK || !strings.Contains(adminRec.Body.String(), `id="auditBody"`) {
		t.Fatalf("admin audit route broken: %d", adminRec.Code)
	}
}

func TestGUT056_VietnameseMetricLocalizationAndTooltips(t *testing.T) {
	router, _ := setupTestRouter(t)

	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	if iconsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for icons.js, got %d", iconsRec.Code)
	}
	iconsBody := iconsRec.Body.String()
	requiredDictTokens := []string{
		"getMetricMeta",
		"Nhiệt độ không khí",
		"Nhiệt độ môi trường không khí",
		"Áp suất khí quyển",
		"Áp suất khí quyển tại trạm",
		"Áp suất mực nước biển",
		"Độ ẩm tương đối",
		"Chỉ số Delta-T (Bốc hơi)",
		"Điểm sương",
		"Tốc độ gió TB",
		"Gió giật",
		"Hướng gió",
		"Bức xạ mặt trời",
		"Chỉ số UV",
		"Lượng mưa tích lũy",
		"Lượng mưa",
		"Mức pin",
		"Cường độ tín hiệu (RSSI)",
	}
	for _, tok := range requiredDictTokens {
		if !strings.Contains(iconsBody, tok) {
			t.Fatalf("icons.js missing standardized Vietnamese metric/tooltip %q", tok)
		}
	}

	for _, jsPath := range []string{"/js/module-view.js", "/js/app.js", "/js/inspector.js"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, jsPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", jsPath, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "getMetricMeta") {
			t.Fatalf("%s must use window.ERPIcons.getMetricMeta for standardized metric labels & tooltips", jsPath)
		}
	}

	modJsRec := httptest.NewRecorder()
	router.ServeHTTP(modJsRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	for _, fcTok := range []string{"Nhiệt độ cảm nhận", "Lượng mưa", "Độ che phủ mây"} {
		if !strings.Contains(modJsRec.Body.String(), fcTok) {
			t.Fatalf("module-view.js missing Vietnamese forecast metric label %q", fcTok)
		}
	}
}

func TestGUT057_CollapsibleSidebarU417NavigationAndA11y(t *testing.T) {
	router, _ := setupTestRouter(t)

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/sidebar-u417.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/sidebar-u417.css, got %d", cssRec.Code)
	}
	cssBody := cssRec.Body.String()
	for _, tok := range []string{
		"Lucian UX/UI Prompt #417 · MIT License (c) 2026 Seokwoooo",
		".u417",
		".u417-sb",
		".u417-pl",
		".u417-tg",
		`[data-theme="light"] .u417`,
		"prefers-reduced-motion: reduce",
	} {
		if !strings.Contains(cssBody, tok) {
			t.Fatalf("sidebar-u417.css missing expected token %q", tok)
		}
	}

	jsRec := httptest.NewRecorder()
	router.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/js/sidebar-u417.js", nil))
	if jsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/sidebar-u417.js, got %d", jsRec.Code)
	}
	jsBody := jsRec.Body.String()
	for _, tok := range []string{
		"Lucian UX/UI Prompt #417 · MIT License (c) 2026 Seokwoooo",
		"U417Sidebar",
		"aria-expanded",
		"aria-current",
		"ArrowDown",
		"ArrowUp",
	} {
		if !strings.Contains(jsBody, tok) {
			t.Fatalf("sidebar-u417.js missing expected token %q", tok)
		}
	}

	htmlRec := httptest.NewRecorder()
	router.ServeHTTP(htmlRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if htmlRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", htmlRec.Code)
	}
	htmlBody := htmlRec.Body.String()
	for _, tok := range []string{
		"/css/sidebar-u417.css",
		"/js/sidebar-u417.js",
		`class="ux u417"`,
		`class="u417-sb"`,
		`class="u417-pl"`,
		`class="u417-tg"`,
		`id="u417IncidentBadge"`,
		`data-tab="overview"`,
		`data-tab="telemetry"`,
		`data-tab="forecast"`,
		`data-tab="fields"`,
		`data-tab="assets"`,
		`data-tab="api-module"`,
		`data-tab="incidents"`,
		`data-tab="audit"`,
	} {
		if !strings.Contains(htmlBody, tok) {
			t.Fatalf("index.html missing collapsible sidebar wiring %q", tok)
		}
	}
	for _, sampleCopy := range []string{"Haru", ">Inbox<", ">Calendar<"} {
		if strings.Contains(htmlBody, sampleCopy) {
			t.Fatalf("index.html leaked sample copy %q from demo snippet", sampleCopy)
		}
	}
}

func TestGUT058_ResponsiveMobileTabletBreakpointsAndTouchSupport(t *testing.T) {
	router, _ := setupTestRouter(t)

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	indexHTML := indexRec.Body.String()
	for _, tok := range []string{"viewport-fit=cover", `id="mobileMenuBtn"`, `id="u417Backdrop"`} {
		if !strings.Contains(indexHTML, tok) {
			t.Fatalf("index.html missing responsive drawer token %q", tok)
		}
	}

	modRec := httptest.NewRecorder()
	router.ServeHTTP(modRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_any", nil))
	if modRec.Code != http.StatusOK || !strings.Contains(modRec.Body.String(), "viewport-fit=cover") || !strings.Contains(modRec.Body.String(), "standalone-chart") {
		t.Fatalf("module-view.html missing responsive viewport/chart class: %d", modRec.Code)
	}

	appCSSRec := httptest.NewRecorder()
	router.ServeHTTP(appCSSRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	appCSS := appCSSRec.Body.String()
	for _, tok := range []string{"@media (max-width: 1024px)", "@media (max-width: 768px)", "@media (max-width: 480px)", "minmax(min(100%,"} {
		if !strings.Contains(appCSS, tok) {
			t.Fatalf("app.css missing responsive rule %q", tok)
		}
	}

	sbCSSRec := httptest.NewRecorder()
	router.ServeHTTP(sbCSSRec, httptest.NewRequest(http.MethodGet, "/css/sidebar-u417.css", nil))
	if !strings.Contains(sbCSSRec.Body.String(), ".is-mobile-open") || !strings.Contains(sbCSSRec.Body.String(), ".u417-backdrop") {
		t.Fatal("sidebar-u417.css missing mobile drawer classes")
	}

	sbJSRec := httptest.NewRecorder()
	router.ServeHTTP(sbJSRec, httptest.NewRequest(http.MethodGet, "/js/sidebar-u417.js", nil))
	if !strings.Contains(sbJSRec.Body.String(), "openMobileDrawer") {
		t.Fatal("sidebar-u417.js missing openMobileDrawer handler")
	}

	chartsJSRec := httptest.NewRecorder()
	router.ServeHTTP(chartsJSRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	if !strings.Contains(chartsJSRec.Body.String(), "ontouchmove") {
		t.Fatal("charts.js missing touch tooltip support")
	}

	for _, jsPath := range []string{"/js/app.js", "/js/module-view.js"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, jsPath, nil))
		if !strings.Contains(rec.Body.String(), "orientationchange") {
			t.Fatalf("%s missing orientationchange responsive reflow handler", jsPath)
		}
	}
}

func TestGUT060_PostgresComposeIsolationAndMigrationContract(t *testing.T) {
	repoRoot := filepath.Join("..", "..", "..", "..")
	for _, composeName := range []string{"docker-compose.synology.yml", "docker-compose.prod.yml"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, composeName))
		if err != nil {
			t.Fatalf("missing %s: %v", composeName, err)
		}
		txt := string(raw)
		if !strings.Contains(txt, "postgres:16-alpine") || !strings.Contains(txt, "POSTGRES_HOST:") {
			t.Fatalf("%s missing postgres:16-alpine or POSTGRES_HOST wiring", composeName)
		}
		if strings.Contains(txt, "5432:5432") {
			t.Fatalf("%s must NOT expose Postgres port 5432 on host network", composeName)
		}
		if strings.Contains(txt, "POSTGRES_PASSWORD:") || strings.Contains(txt, "POSTGRES_DB: ${") {
			t.Fatalf("%s must NOT override .env.prod Postgres variables via environment interpolation", composeName)
		}
	}
	sql003, err := os.ReadFile(filepath.Join(repoRoot, "db", "migrations", "003_security_rls_and_audit_immutability.sql"))
	if err != nil {
		t.Fatalf("missing 003_security_rls_and_audit_immutability.sql: %v", err)
	}
	if !strings.Contains(string(sql003), "trg_compliance_audit_immutable") {
		t.Fatal("003_security_rls_and_audit_immutability.sql missing audit immutability trigger")
	}
}

func TestGUT061_AuthLoginLogoutSessionAndPBKDF2(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	h := NewHandler(svc, store, hub, log)
	am := h.auth
	if err := am.RegisterUser("operator@tanbaocorp.vn", "Test Operator", "OPERATOR", "OpTestPass!2026"); err != nil {
		t.Fatalf("RegisterUser failed: %v", err)
	}
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "internal-api-key",
	})

	badBody := strings.NewReader(`{"email":"operator@tanbaocorp.vn","password":"wrong"}`)
	badRec := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", badBody)
	badReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized || !strings.Contains(badRec.Body.String(), `"tries_left":2`) {
		t.Fatalf("expected 401 with tries_left=2, got %d %s", badRec.Code, badRec.Body.String())
	}

	okBody := strings.NewReader(`{"email":"operator@tanbaocorp.vn","password":"OpTestPass!2026"}`)
	okRec := httptest.NewRecorder()
	okReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", okBody)
	okReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), `"ok":true`) {
		t.Fatalf("expected 200 login ok, got %d %s", okRec.Code, okRec.Body.String())
	}
	cookies := okRec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "axistech_session" {
		t.Fatalf("expected axistech_session cookie, got %+v", cookies)
	}

	meRec := httptest.NewRecorder()
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.AddCookie(cookies[0])
	router.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), `"authenticated":true`) {
		t.Fatalf("expected authenticated:true on /api/auth/me, got %d %s", meRec.Code, meRec.Body.String())
	}

	outRec := httptest.NewRecorder()
	router.ServeHTTP(outRec, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if outRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/logout, got %d", outRec.Code)
	}
}

func TestGUT062_ModuleAxistechBrandingLogoLoginU062AndMobileFocus(t *testing.T) {
	router, _ := setupTestRouter(t)

	logoRec := httptest.NewRecorder()
	router.ServeHTTP(logoRec, httptest.NewRequest(http.MethodGet, "/img/logo.png", nil))
	if logoRec.Code != http.StatusOK || logoRec.Body.Len() < 100 || !bytes.HasPrefix(logoRec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("expected valid PNG /img/logo.png, got status=%d len=%d", logoRec.Code, logoRec.Body.Len())
	}

	for _, loginRoute := range []string{"/login", "/tbsgagtech/v1/login"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, loginRoute, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on %s, got %d", loginRoute, rec.Code)
		}
		html := rec.Body.String()
		for _, tok := range []string{"Module Axistech", "/img/logo.png", "u062", "login-u062.css", "login-u062.js", "admin@tanbaocorp.vn"} {
			if !strings.Contains(html, tok) {
				t.Fatalf("%s missing token %q", loginRoute, tok)
			}
		}
		for _, sample := range []string{"Lumen", "Seoyeon", "lumen2026"} {
			if strings.Contains(html, sample) {
				t.Fatalf("%s leaked sample string %q", loginRoute, sample)
			}
		}
	}

	idxRec := httptest.NewRecorder()
	router.ServeHTTP(idxRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(idxRec.Body.String(), "Module Axistech") || !strings.Contains(idxRec.Body.String(), `id="logoutBtn"`) {
		t.Fatal("index.html missing Module Axistech brand or logoutBtn")
	}

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if !strings.Contains(cssRec.Body.String(), "overflow-x: clip") {
		t.Fatal("app.css must use overflow-x: clip so sticky sidebar stays pinned")
	}

	chartsRec := httptest.NewRecorder()
	router.ServeHTTP(chartsRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	if !strings.Contains(chartsRec.Body.String(), "focus-chart-bar") {
		t.Fatal("charts.js missing mobile/tablet Focus Chart mode")
	}
}

func TestGUT045_RateLimiterAndRequireAPIKeyMutationGuard(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	router := NewRouterWithOptions(NewHandler(svc, store, hub, log), log, RouterSecurityOptions{
		RateLimitRPM:  3,
		RequireAPIKey: true,
		APIKey:        "erp-mutation-secret",
	})

	reqNoKey := httptest.NewRequest(http.MethodPost, "/api/erp/v1/sync/now", nil)
	reqNoKey.RemoteAddr = "198.51.100.10:12345"
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, reqNoKey)
	if rec1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without API key, got %d", rec1.Code)
	}

	reqWithKey := httptest.NewRequest(http.MethodPost, "/api/erp/v1/sync/now", nil)
	reqWithKey.RemoteAddr = "198.51.100.10:12345"
	reqWithKey.Header.Set("X-API-Key", "erp-mutation-secret")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, reqWithKey)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-API-Key, got %d: %s", rec2.Code, rec2.Body.String())
	}

	reqGetNoKey := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqGetNoKey.RemoteAddr = "198.51.100.10:12345"
	recGetNoKey := httptest.NewRecorder()
	router.ServeHTTP(recGetNoKey, reqGetNoKey)
	if recGetNoKey.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated ERP GET with RequireAPIKey, got %d", recGetNoKey.Code)
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqGet.RemoteAddr = "198.51.100.10:12345"
	reqGet.Header.Set("X-API-Key", "erp-mutation-secret")
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, reqGet)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for 2nd keyed request within RPM limit, got %d", rec3.Code)
	}

	reqGet3 := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqGet3.RemoteAddr = "198.51.100.10:12345"
	reqGet3.Header.Set("X-API-Key", "erp-mutation-secret")
	rec3b := httptest.NewRecorder()
	router.ServeHTTP(rec3b, reqGet3)
	if rec3b.Code != http.StatusOK {
		t.Fatalf("expected 200 for 3rd keyed request within RPM limit, got %d", rec3b.Code)
	}

	reqLimited := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqLimited.RemoteAddr = "198.51.100.10:12345"
	reqLimited.Header.Set("X-API-Key", "erp-mutation-secret")
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, reqLimited)
	if rec4.Code != http.StatusTooManyRequests || rec4.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 rate limit on 4th keyed request, got %d", rec4.Code)
	}
}

func TestGUT044_TelemetryHistoryEndpointAndHydrationWiring(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/telemetry/history?project_id=p1&device_id=d1&hours=24", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on telemetry history endpoint, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"temperature"`) {
		t.Fatalf("expected temperature history reading fallback in response, got %s", rec.Body.String())
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if !strings.Contains(appRec.Body.String(), "/api/erp/v1/telemetry/history") || !strings.Contains(appRec.Body.String(), "ingestHistoryReadings") {
		t.Fatal("app.js missing telemetry history hydration wiring")
	}
}

func TestGUT063_UIGuardRightClickAndDevToolsShortcutLock(t *testing.T) {
	router, _ := setupTestRouter(t)

	guardRec := httptest.NewRecorder()
	router.ServeHTTP(guardRec, httptest.NewRequest(http.MethodGet, "/js/ui-guard.js", nil))
	if guardRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/ui-guard.js, got %d", guardRec.Code)
	}
	guardBody := guardRec.Body.String()
	for _, token := range []string{"contextmenu", "F12", "preventDefault"} {
		if !strings.Contains(guardBody, token) {
			t.Fatalf("ui-guard.js missing %q", token)
		}
	}

	for _, pagePath := range []string{"/", "/login", "/tbsgagtech/v1/modules/devices/demo"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pagePath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", pagePath, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `/js/ui-guard.js`) {
			t.Fatalf("page %s missing /js/ui-guard.js include", pagePath)
		}
	}
}

func TestGUT064_VietnamUTCPlus7DisplayConversion(t *testing.T) {
	router, _ := setupTestRouter(t)

	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	if iconsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/icons.js, got %d", iconsRec.Code)
	}
	if !strings.Contains(iconsRec.Body.String(), "window.ERPTime") || !strings.Contains(iconsRec.Body.String(), "VN_OFFSET_MS") {
		t.Fatal("icons.js missing window.ERPTime / VN_OFFSET_MS")
	}

	checks := []struct {
		path   string
		tokens []string
	}{
		{"/", []string{"UTC+7 (VN)", "Last Reported (UTC+7)", "Time (UTC+7)", "Timestamp (UTC+7)"}},
		{"/tbsgagtech/v1/modules/devices/demo", []string{"UTC+7"}},
		{"/js/app.js", []string{"ERPTime.formatDateTime", "UTC+7"}},
		{"/js/module-view.js", []string{"ERPTime.formatTableDateTime", "UTC+7"}},
		{"/js/charts.js", []string{"ERPTime.formatDateTime", "UTC+7"}},
		{"/js/login-u062.js", []string{"fmtVnLogin", "UTC+7"}},
	}
	for _, tc := range checks {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, tok := range tc.tokens {
			if !strings.Contains(body, tok) {
				t.Fatalf("%s missing UTC+7 token %q", tc.path, tok)
			}
		}
	}
}

func TestGUT065_MobileGridAntiBlowoutAndForecastCardCSS(t *testing.T) {
	router, _ := setupTestRouter(t)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", rec.Code)
	}
	css := rec.Body.String()
	for _, tok := range []string{
		"min-width: 0;",
		".data-table.mobile-cards",
		"content: attr(data-label);",
		"flex: 0 0 158px;",
		".forecast-day-card .weather-sym-badge",
		"#securityPostureGrid",
		"#quickSearchBtn span:not(.sr-only)",
	} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing mobile layout token %q", tok)
		}
	}
	if strings.Contains(css, "grid-template-columns: repeat(3, minmax(0, 1fr))") {
		t.Fatal("app.css still contains conflicting 480px .forecast-symbol-strip grid override")
	}
}

func TestGUT066_MobileStackedCardsMarkupAndDataLabels(t *testing.T) {
	router, _ := setupTestRouter(t)

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	indexHTML := indexRec.Body.String()
	if strings.Count(indexHTML, "mobile-cards") < 8 {
		t.Fatalf("expected at least 8 mobile-cards tables in index.html, got %d", strings.Count(indexHTML, "mobile-cards"))
	}
	for _, ariaTok := range []string{`aria-label="Quick Search"`, `aria-label="Sync Now"`, `aria-label="Toggle Theme"`} {
		if !strings.Contains(indexHTML, ariaTok) {
			t.Fatalf("index.html missing compact button accessibility attribute %s", ariaTok)
		}
	}

	modHTMLRec := httptest.NewRecorder()
	router.ServeHTTP(modHTMLRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/demo", nil))
	if modHTMLRec.Code != http.StatusOK || !strings.Contains(modHTMLRec.Body.String(), "mobile-cards") {
		t.Fatalf("module-view.html missing mobile-cards class (status=%d)", modHTMLRec.Code)
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	appJS := appRec.Body.String()
	for _, lbl := range []string{
		`data-label="Last Reported (UTC+7)"`,
		`data-label="Rain 1h (mm)"`,
		`data-label="GPS Position"`,
		`data-label="Actions"`,
		`data-label="Condition"`,
		`data-label="Chain Hash"`,
		`data-label="Thời gian (UTC+7)"`,
	} {
		if !strings.Contains(appJS, lbl) {
			t.Fatalf("app.js missing %s", lbl)
		}
	}

	modJSRec := httptest.NewRecorder()
	router.ServeHTTP(modJSRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	modJS := modJSRec.Body.String()
	for _, lbl := range []string{`data-label="Thời gian (UTC+7)"`, `data-label="Độ sâu"`, `data-label="Thời tiết"`, `data-label="Đơn vị"`} {
		if !strings.Contains(modJS, lbl) {
			t.Fatalf("module-view.js missing %s", lbl)
		}
	}
}

func TestGUT067_MobileDeviceHeaderMetaChipsAndSoilChips(t *testing.T) {
	router, _ := setupTestRouter(t)

	for _, tc := range []struct {
		path   string
		tokens []string
	}{
		{"/css/app.css", []string{".detail-meta-chips", ".sensor-status-group", ".soil-meta-chips", ".badge.badge-wrap"}},
		{"/js/app.js", []string{"detail-meta-chips", "detail-meta-chip", "sensor-status-group", "badge-wrap"}},
		{"/js/charts.js", []string{"soil-meta-chips", "soil-chip"}},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, tok := range tc.tokens {
			if !strings.Contains(body, tok) {
				t.Fatalf("%s missing chip token %q", tc.path, tok)
			}
		}
	}
}

