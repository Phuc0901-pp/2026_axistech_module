package api

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
