package api

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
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
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func setupAuthenticatedTestRouter(t *testing.T) (http.Handler, *http.Cookie) {
	t.Helper()
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "test-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	if err := h.auth.RegisterUser("gut077admin@tanbaocorp.vn", "GUT077 Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatal(err)
	}
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "gut077-test-key",
	})

	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"gut077admin@tanbaocorp.vn","password":"AdminPass!2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	cookies := loginRec.Result().Cookies()
	if loginRec.Code != http.StatusOK || len(cookies) == 0 {
		t.Fatalf("expected 200 and session cookie from /api/auth/login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	return router, cookies[0]
}

func readStaticOrBundled(path string) ([]byte, error) {
	route := "/" + strings.TrimPrefix(path, "static/")
	if b, ok := bundledAssets[route]; ok {
		return b.data, nil
	}
	raw, err := fs.ReadFile(staticFiles, path)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(path, ".html") {
		return resolveHTMLIncludes(raw), nil
	}
	return raw, nil
}

func TestGUT077_StaticAssetCacheBustingAndBackwardsCompat(t *testing.T) {
	router, sessionCookie := setupAuthenticatedTestRouter(t)

	if staticBuildVersion == "" {
		t.Fatal("expected non-empty staticBuildVersion")
	}

	pageAssetExpectations := []struct {
		path   string
		assets []struct {
			attr string
			href string
		}
	}{
		{
			path: "/",
			assets: []struct {
				attr string
				href string
			}{
				{attr: "href", href: "/css/charts-interactive.css"},
				{attr: "href", href: "/css/kpi-u098.css"},
				{attr: "href", href: "/css/toasts-u070.css"},
				{attr: "href", href: "/css/copy-u008.css"},
				{attr: "src", href: "/js/kpi-u098.js"},
				{attr: "src", href: "/js/toasts-u070.js"},
				{attr: "src", href: "/js/copy-u008.js"},
			},
		},
		{
			path: "/module-view.html",
			assets: []struct {
				attr string
				href string
			}{
				{attr: "href", href: "/css/charts-interactive.css"},
				{attr: "href", href: "/css/toasts-u070.css"},
				{attr: "href", href: "/css/copy-u008.css"},
				{attr: "src", href: "/js/toasts-u070.js"},
				{attr: "src", href: "/js/copy-u008.js"},
			},
		},
	}

	// 1. Authenticated / and /module-view.html version headers, no-store Cache-Control, and ?v=<staticBuildVersion> injection.
	for _, tc := range pageAssetExpectations {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.AddCookie(sessionCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", tc.path, rec.Code)
		}
		if gotVer := rec.Header().Get("X-App-Version"); gotVer != staticBuildVersion {
			t.Fatalf("GET %s X-App-Version = %q, want %q", tc.path, gotVer, staticBuildVersion)
		}
		if gotCC := rec.Header().Get("Cache-Control"); gotCC != "no-store, no-cache, must-revalidate" {
			t.Fatalf("GET %s Cache-Control = %q, want %q", tc.path, gotCC, "no-store, no-cache, must-revalidate")
		}

		body := rec.Body.String()
		for _, asset := range tc.assets {
			versionedAttr := asset.attr + `="` + asset.href + `?v=` + staticBuildVersion + `"`
			if !strings.Contains(body, versionedAttr) {
				t.Fatalf("GET %s missing versioned asset attribute %s", tc.path, versionedAttr)
			}
			unversionedAttr := asset.attr + `="` + asset.href + `"`
			if strings.Contains(body, unversionedAttr) {
				t.Fatalf("GET %s still contains unversioned asset attribute %s", tc.path, unversionedAttr)
			}
		}
	}

	// Fetching versioned CSS & JS assets must return immutable Cache-Control.
	for _, assetPath := range []string{
		"/css/charts-interactive.css?v=" + staticBuildVersion,
		"/js/toasts-u070.js?v=" + staticBuildVersion,
	} {
		req := httptest.NewRequest(http.MethodGet, assetPath, nil)
		req.AddCookie(sessionCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", assetPath, rec.Code)
		}
		if gotCC := rec.Header().Get("Cache-Control"); gotCC != "public, max-age=31536000, immutable" {
			t.Fatalf("GET %s Cache-Control = %q, want %q", assetPath, gotCC, "public, max-age=31536000, immutable")
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("GET %s returned empty body", assetPath)
		}
	}

	// 2. static/js/app.js backwards compatibility, module wiring, and zero inline onclick=.
	appRaw, err := readStaticOrBundled("static/js/app.js")
	if err != nil {
		t.Fatalf("read static/js/app.js: %v", err)
	}
	appJS := string(appRaw)
	for _, required := range []string{
		"const PAGE_SIZE = 5;",
		"const ACCESS_PAGE_SIZE = 5;",
		"orientationchange",
		"ERPToasts",
		"ERPCopyButton",
		"ERPKpiRolling",
	} {
		if !strings.Contains(appJS, required) {
			t.Fatalf("static/js/app.js missing required token %q", required)
		}
	}
	if strings.Contains(strings.ToLower(appJS), "onclick=") {
		t.Fatal("static/js/app.js must not contain inline onclick= handlers")
	}

	// 3. static/js/module-view.js backwards compatibility, module wiring, ts: timestamps, and zero inline onclick=.
	mvRaw, err := readStaticOrBundled("static/js/module-view.js")
	if err != nil {
		t.Fatalf("read static/js/module-view.js: %v", err)
	}
	mvJS := string(mvRaw)
	for _, required := range []string{
		"orientationchange",
		"ERPToasts",
		"ERPCopyButton",
		"renderRealtimeSeries",
		"ts:",
	} {
		if !strings.Contains(mvJS, required) {
			t.Fatalf("static/js/module-view.js missing required token %q", required)
		}
	}
	if strings.Contains(strings.ToLower(mvJS), "onclick=") {
		t.Fatal("static/js/module-view.js must not contain inline onclick= handlers")
	}
}

func TestGUT078_TokenModuleIframeEmbedAllowedWhileAdminDenied(t *testing.T) {
	router, sessionCookie := setupAuthenticatedTestRouter(t)

	// 1. Token-encrypted isolated module pages allow iframe embedding by default (frame-ancestors *) without X-Frame-Options: DENY.
	for _, modPath := range []string{
		"/tbsgagtech/v1/modules/devices/dev_demo",
		"/tbsgagtech/v1/modules/forecast/fcp_demo",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, modPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", modPath, rec.Code)
		}
		if xfo := rec.Header().Get("X-Frame-Options"); xfo != "" {
			t.Fatalf("GET %s should omit X-Frame-Options to permit iframe embed, got %q", modPath, xfo)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors *") {
			t.Fatalf("GET %s expected frame-ancestors * in CSP, got %q", modPath, csp)
		}
	}

	// 2. Admin / Login / API routes remain strictly protected with X-Frame-Options: DENY.
	for _, lockedPath := range []string{
		"/",
		"/login",
		"/tbsgagtech/v1/overview",
		"/health/live",
		"/api/erp/v1/telemetry",
	} {
		req := httptest.NewRequest(http.MethodGet, lockedPath, nil)
		req.AddCookie(sessionCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("GET %s expected X-Frame-Options=DENY, got %q", lockedPath, got)
		}
	}

	// Non-GET/HEAD requests on module routes remain denied from framing.
	postRec := httptest.NewRecorder()
	router.ServeHTTP(postRec, httptest.NewRequest(http.MethodPost, "/tbsgagtech/v1/modules/devices/dev_demo", nil))
	if got := postRec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("POST /modules/devices/ expected X-Frame-Options=DENY, got %q", got)
	}

	// 3. Explicit 'none' completely locks iframe embedding on module routes.
	t.Setenv("EMBED_ALLOWED_ORIGINS", "'none'")
	noneRec := httptest.NewRecorder()
	router.ServeHTTP(noneRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_demo", nil))
	if csp := noneRec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("expected frame-ancestors 'none' in CSP, got %q", csp)
	}

	// 4. Whitelist mode via EMBED_ALLOWED_ORIGINS restricts frame-ancestors to explicit HTTPS origins & ignores CSP injection.
	t.Setenv("EMBED_ALLOWED_ORIGINS", "https://sonongnhan.vn, https://bad.com;script-src 'unsafe-inline'")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_demo", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	want := "frame-ancestors 'self' https://sonongnhan.vn"
	if !strings.Contains(csp, want) {
		t.Fatalf("expected restricted %q in CSP, got %q", want, csp)
	}
	if strings.Contains(csp, "bad.com") {
		t.Fatalf("unexpected injected origin in CSP: %q", csp)
	}
}

func TestGUT080_CleanSemanticUILabelsAnd5_6_5Pagination(t *testing.T) {
	router, _ := setupTestRouter(t)

	// 1. Rendered HTML for /, /login, and /module-view.html (via NewRouter) contains ZERO uncertified claim strings.
	forbiddenClaims := []string{
		"ISO ",
		"ISA-101",
		"chuẩn ISO",
		"đạt chuẩn",
		"WGS84 Verified",
		"ISO PAGE",
	}
	for _, path := range []string{"/", "/login", "/module-view.html"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, rec.Code)
		}
		html := rec.Body.String()
		lowerHTML := strings.ToLower(html)
		for _, claim := range forbiddenClaims {
			if strings.Contains(lowerHTML, strings.ToLower(claim)) {
				t.Fatalf("GET %s rendered HTML must not contain uncertified claim string %q", path, claim)
			}
		}
	}

	// 2. static/index.html contains sidebar tab pager markup and IDs.
	indexRaw, err := readStaticOrBundled("static/index.html")
	if err != nil {
		t.Fatalf("read static/index.html: %v", err)
	}
	indexHTML := string(indexRaw)
	for _, tok := range []string{
		`class="u417-pager"`,
		"data-tab-page-prev",
		"data-tab-page-next",
		`id="u417TabPageInfo"`,
	} {
		if !strings.Contains(indexHTML, tok) {
			t.Fatalf("static/index.html missing required pager token %q", tok)
		}
	}

	// 3. 5 / 6 / 5 pagination constants across app.js, module-view.js, and charts.js.
	jsTokenChecks := []struct {
		file   string
		tokens []string
	}{
		{
			file: "static/js/app.js",
			tokens: []string{
				"const PAGE_SIZE = 5;",
				"const API_MODULE_PAGE_SIZE = 5;",
				"const ACCESS_PAGE_SIZE = 5;",
				"const TABS_PER_PAGE = 5;",
				"const PILLS_PER_PAGE = 5;",
				"const METRICS_PER_PAGE = 5;",
				"formatComplianceLabel",
				"Hiệu năng & Độ tin cậy hệ thống",
				"Mã hóa & Kiểm soát truy cập",
				"Kiến trúc tách lớp dịch vụ",
				"Chuẩn thời gian UTC / UTC+7",
				"product-card-head",
				"product-card-badges",
				"metric-pills-grid-5",
				"metrics-grid-5",
				"pill-pager",
			},
		},
		{
			file: "static/js/module-view.js",
			tokens: []string{
				"const PAGE_SIZE = 5;",
				"const PILLS_PER_PAGE = 5;",
				"metric-pills-grid-5",
				"pill-pager",
			},
		},
		{
			file: "static/js/charts.js",
			tokens: []string{
				"const CHARTS_PER_PAGE = 6;",
			},
		},
	}
	for _, tc := range jsTokenChecks {
		raw, err := readStaticOrBundled(tc.file)
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		content := string(raw)
		for _, tok := range tc.tokens {
			if !strings.Contains(content, tok) {
				t.Fatalf("%s missing required pagination constant %q", tc.file, tok)
			}
		}
	}

	// 4. CSS contracts across app.css, sidebar-u417.css, and charts-interactive.css.
	cssChecks := []struct {
		file   string
		tokens []string
	}{
		{
			file:   "static/css/app.css",
			tokens: []string{".chart-grid-pager", "prefers-reduced-motion"},
		},
		{
			file:   "static/css/sidebar-u417.css",
			tokens: []string{".u417-pager", "prefers-reduced-motion"},
		},
		{
			file:   "static/css/charts-interactive.css",
			tokens: []string{".chart-grid-pager", "prefers-reduced-motion"},
		},
	}
	for _, tc := range cssChecks {
		raw, err := readStaticOrBundled(tc.file)
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		content := string(raw)
		for _, tok := range tc.tokens {
			if !strings.Contains(content, tok) {
				t.Fatalf("%s missing required CSS token %q", tc.file, tok)
			}
		}
	}
}

func TestGUT102_ForecastAccuracyAndWeatherIcons(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gut102-init"); err != nil {
		t.Fatal(err)
	}
	projects := store.GetProjects()
	if len(projects) == 0 {
		t.Fatal("expected at least 1 project")
	}
	pid := projects[0].ID

	// 1. Store.SaveForecast preserves upstream CurrentStepIndex timestamp across merges.
	fVal := func(v float64) *float64 { return &v }
	t0 := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)
	t3 := t0.Add(3 * time.Hour)
	t4 := t0.Add(9 * time.Hour)
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider:         "MET Norway",
			Status:           "CONNECTED",
			CurrentStepIndex: 0,
			Steps: []domain.ForecastStep{
				{TimeUTC: t0, Temperature: fVal(27.0), Symbol: "partlycloudy_day"},
				{TimeUTC: t1, Temperature: fVal(28.0), Symbol: "cloudy"},
				{TimeUTC: t4.Add(-time.Hour), Temperature: fVal(33.0), IntervalHours: 6, Precipitation6h: fVal(5.0), Symbol: "cloudy"},
			},
		},
	})
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider:         "MET Norway",
			Status:           "CONNECTED",
			CurrentStepIndex: 1, // points to t2, NOT t3
			Steps: []domain.ForecastStep{
				{TimeUTC: t1, Temperature: fVal(28.5), IntervalHours: 1, Symbol: "lightrainshowers_day"},
				{TimeUTC: t2, Temperature: fVal(29.0), IntervalHours: 1, Precipitation6h: fVal(4.5), WindSpeed: fVal(12.3), Symbol: "fair_day"},
				{TimeUTC: t3, Temperature: fVal(30.0), IntervalHours: 1, Precipitation1h: fVal(1.2), WindSpeed: fVal(9.4), Symbol: "rainshowers_night"},
				{TimeUTC: t4, Temperature: fVal(34.0), IntervalHours: 6, Precipitation6h: fVal(17.8), WindSpeed: fVal(7.0), Symbol: "rainshowers_day"},
			},
		},
	})
	saved := store.GetForecast(pid)
	if saved == nil || len(saved.MetNorway.Steps) != 5 {
		t.Fatalf("expected 5 merged steps, got %+v", saved)
	}
	cur := saved.MetNorway.Steps[saved.MetNorway.CurrentStepIndex]
	if !cur.TimeUTC.Equal(t2) {
		t.Fatalf("expected CurrentStepIndex to preserve upstream t2=%v, got %v (idx=%d)", t2, cur.TimeUTC, saved.MetNorway.CurrentStepIndex)
	}

	// 2. GetForecastModule does NOT fall back to precipitation_6h for precipitation_1h and populates sym/r1/ws on chart.points.
	h := NewHandler(svc, store, hub, log)
	if err := h.auth.RegisterUser("gut102@tanbaocorp.vn", "GUT102 Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatal(err)
	}
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "gut102-test-key",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"gut102@tanbaocorp.vn","password":"AdminPass!2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK || len(loginRec.Result().Cookies()) == 0 {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	cookie := loginRec.Result().Cookies()[0]

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog?project_id="+url.QueryEscape(pid), nil)
	catReq.AddCookie(cookie)
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Forecasts []struct {
			Token string `json:"token"`
		} `json:"forecasts"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Forecasts) == 0 {
		t.Fatalf("catalog failed: %d %s", catRec.Code, catRec.Body.String())
	}
	fcTok := url.PathEscape(cat.Forecasts[0].Token)

	rainRec := httptest.NewRecorder()
	router.ServeHTTP(rainRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/"+fcTok+"?metric=precipitation_1h&sort_by=time&sort_dir=asc", nil))
	var rainOut struct {
		Table struct {
			Rows []struct {
				TimeUTC       string   `json:"time_utc"`
				IntervalHours int      `json:"interval_hours"`
				Value         *float64 `json:"value"`
			} `json:"rows"`
		} `json:"table"`
		Chart struct {
			Points []struct {
				T   string   `json:"t"`
				V   float64  `json:"v"`
				IH  int      `json:"ih"`
				Sym string   `json:"sym"`
				R1  *float64 `json:"r1"`
				R6  *float64 `json:"r6"`
				WS  *float64 `json:"ws"`
			} `json:"points"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(rainRec.Body.Bytes(), &rainOut); err != nil {
		t.Fatalf("unmarshal precipitation_1h failed: %v", err)
	}
	foundT2, foundT4 := false, false
	for _, r := range rainOut.Table.Rows {
		if r.TimeUTC == t2.Format(time.RFC3339) {
			foundT2 = true
			if r.Value != nil {
				t.Fatalf("expected nil precipitation_1h for 1h step t2 (only precipitation_6h set), got %v", *r.Value)
			}
		}
		if r.TimeUTC == t4.Format(time.RFC3339) {
			foundT4 = true
			if r.IntervalHours != 6 || r.Value == nil || *r.Value != 17.8 {
				t.Fatalf("expected 6h step t4 with value=17.8 and interval_hours=6, got %+v", r)
			}
		}
	}
	if !foundT2 || !foundT4 {
		t.Fatalf("expected t2 and t4 rows in forecast table: %+v", rainOut.Table.Rows)
	}
	if len(rainOut.Chart.Points) != 2 ||
		rainOut.Chart.Points[0].Sym != "rainshowers_night" || rainOut.Chart.Points[0].R1 == nil || rainOut.Chart.Points[0].WS == nil ||
		rainOut.Chart.Points[1].IH != 6 || rainOut.Chart.Points[1].R6 == nil || *rainOut.Chart.Points[1].R6 != 17.8 {
		t.Fatalf("expected 2 chart points (t3, t4) with sym/r1/r6/ih/ws populated, got %+v", rainOut.Chart.Points)
	}

	// 3. Static JS contracts for weather icons & forecast slicing.
	iconsRaw, err := readStaticOrBundled("static/js/icons.js")
	if err != nil {
		t.Fatal(err)
	}
	iconsJS := string(iconsRaw)
	idxLight := strings.Index(iconsJS, `s.includes("lightrainshowers")`)
	idxShowers := strings.Index(iconsJS, `s.includes("rainshowers")`)
	if idxLight < 0 || idxShowers < 0 || idxLight >= idxShowers {
		t.Fatalf("icons.js must check lightrainshowers before rainshowers (light=%d, showers=%d)", idxLight, idxShowers)
	}
	if strings.Contains(iconsJS, `"Ổn định"`) {
		t.Fatal(`icons.js must not map empty weather symbol to "Ổn định"`)
	}

	mvRaw, err := readStaticOrBundled("static/js/module-view.js")
	if err != nil {
		t.Fatal(err)
	}
	mvJS := string(mvRaw)
	if !strings.Contains(mvJS, "cur[state.metric]") {
		t.Fatal("module-view.js must read cur[state.metric] for nowV")
	}
	if strings.Count(mvJS, "window.ERPIcons?.refresh();") < 2 {
		t.Fatal("module-view.js must call window.ERPIcons?.refresh() in both renderDeviceView and renderForecastView")
	}

	appRaw, err := readStaticOrBundled("static/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(appRaw), "steps.slice(curIdx, curIdx + 24)") {
		t.Fatal("app.js must slice upcoming forecast steps starting from current_step_index")
	}
}
