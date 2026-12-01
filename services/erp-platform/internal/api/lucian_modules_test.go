package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func newLucianModulesTestRouter(t *testing.T) http.Handler {
	t.Helper()
	store, err := repository.NewStore("")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, nil, hub, log)
	return NewRouter(NewHandler(svc, store, hub, log), log)
}

func assertStrictCSPHeader(t *testing.T, path string, header http.Header) {
	t.Helper()
	csp := header.Get("Content-Security-Policy")
	if csp == "" {
		t.Fatalf("%s missing Content-Security-Policy header", path)
	}
	var scriptSrc string
	for _, directive := range strings.Split(csp, ";") {
		d := strings.TrimSpace(directive)
		if strings.HasPrefix(d, "script-src ") || d == "script-src" {
			scriptSrc = d
			break
		}
	}
	if scriptSrc != "script-src 'self'" {
		t.Fatalf("%s expected strict script-src 'self', got %q (full CSP: %q)", path, scriptSrc, csp)
	}
}

func assertNoUnsafeInlineHandlers(t *testing.T, name, body string) {
	t.Helper()
	inlineEventAttrRe := regexp.MustCompile(`(?i)\bon(?:click|change|input|submit|load|error|mouseover|focus|blur)\s*=\s*[^=]`)
	if loc := inlineEventAttrRe.FindString(body); loc != "" {
		t.Fatalf("%s contains unsafe inline event handler %q", name, loc)
	}
	if strings.Contains(strings.ToLower(body), "javascript:") {
		t.Fatalf("%s contains unsafe javascript: URI", name)
	}
}

func assertExternalScriptsOnly(t *testing.T, name, htmlBody string) {
	t.Helper()
	scriptTagRe := regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	matches := scriptTagRe.FindAllStringSubmatch(htmlBody, -1)
	if len(matches) == 0 {
		t.Fatalf("%s expected external <script src=...> tags, found none", name)
	}
	srcAttrRe := regexp.MustCompile(`(?i)\bsrc\s*=\s*"([^"]+)"`)
	for _, m := range matches {
		attrs, inner := m[1], strings.TrimSpace(m[2])
		if !srcAttrRe.MatchString(attrs) {
			t.Fatalf("%s contains inline <script> tag without src attribute: <script%s>", name, attrs)
		}
		if inner != "" {
			t.Fatalf("%s contains non-empty inline <script> body: %q", name, inner)
		}
	}
	assertNoUnsafeInlineHandlers(t, name, htmlBody)
}

func TestGUT076_LucianModules098_070_008StrictCSPAndMIT(t *testing.T) {
	router := newLucianModulesTestRouter(t)

	type moduleAssetSpec struct {
		path           string
		kind           string
		moduleID       string
		darkSelector   string
		lightSelector  string
		globalSymbol   string
		requiredTokens []string
		requiredAPIs   []string
	}

	assets := []moduleAssetSpec{
		{
			path:          "/css/kpi-u098.css",
			kind:          "css",
			moduleID:      "#098",
			darkSelector:  ":root",
			lightSelector: `[data-theme="light"]`,
			requiredTokens: []string{
				"--ux-page:",
				"--ux-surface:",
				"--ux-surface-2:",
				"--ux-surface-3:",
				"--ux-line:",
				"--ux-ink:",
				"--ux-ink-2:",
				"--ux-ink-3:",
				"--ux-accent:",
				"--ux-mint:",
				"--ux-danger:",
			},
		},
		{
			path:         "/js/kpi-u098.js",
			kind:         "js",
			moduleID:     "#098",
			globalSymbol: "ERPKpiRolling",
			requiredAPIs: []string{"attach:", "update:", "mountWidget:", "detach:"},
		},
		{
			path:          "/css/toasts-u070.css",
			kind:          "css",
			moduleID:      "#070",
			darkSelector:  ".u070",
			lightSelector: `[data-theme="light"] .u070`,
			requiredTokens: []string{
				"--ux-page:",
				"--ux-surface:",
				"--ux-surface-2:",
				"--ux-surface-3:",
				"--ux-line:",
				"--ux-ink:",
				"--ux-ink-2:",
				"--ux-ink-3:",
				"--ux-accent:",
				"--ux-mint:",
				"--ux-warn:",
				"--ux-danger:",
			},
		},
		{
			path:         "/js/toasts-u070.js",
			kind:         "js",
			moduleID:     "#070",
			globalSymbol: "ERPToasts",
			requiredAPIs: []string{"show:", "loading:", "success:", "error:", "info:", "update:", "dismiss:", "clear:"},
		},
		{
			path:          "/css/copy-u008.css",
			kind:          "css",
			moduleID:      "#008",
			darkSelector:  ":root",
			lightSelector: `[data-theme="light"]`,
			requiredTokens: []string{
				"--ux-page:",
				"--ux-surface:",
				"--ux-surface-2:",
				"--ux-surface-3:",
				"--ux-line:",
				"--ux-ink:",
				"--ux-ink-2:",
				"--ux-ink-3:",
				"--ux-accent:",
				"--ux-mint:",
			},
		},
		{
			path:         "/js/copy-u008.js",
			kind:         "js",
			moduleID:     "#008",
			globalSymbol: "ERPCopyButton",
			requiredAPIs: []string{"bind:", "unbind:", "copy:"},
		},
	}

	cssBlockRe := func(selector string) *regexp.Regexp {
		return regexp.MustCompile(`(?s)` + regexp.QuoteMeta(selector) + `\s*\{(.*?)\}`)
	}

	for _, asset := range assets {
		asset := asset
		t.Run(asset.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, asset.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d", asset.path, rec.Code)
			}
			assertStrictCSPHeader(t, asset.path, rec.Header())

			body := rec.Body.String()
			if strings.TrimSpace(body) == "" {
				t.Fatalf("GET %s returned empty body", asset.path)
			}

			expectedHeader := "/* Lucian UX/UI Prompt " + asset.moduleID + " · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/" + asset.moduleID + " */"
			if !strings.HasPrefix(strings.TrimPrefix(body, "\ufeff"), expectedHeader) {
				t.Fatalf("%s missing exact Lucian MIT header %q", asset.path, expectedHeader)
			}

			if strings.Contains(strings.ToLower(body), "<script") {
				t.Fatalf("%s must not contain <script", asset.path)
			}
			assertNoUnsafeInlineHandlers(t, asset.path, body)

			switch asset.kind {
			case "css":
				darkMatch := cssBlockRe(asset.darkSelector).FindStringSubmatch(body)
				if len(darkMatch) < 2 {
					t.Fatalf("%s missing dark token block for selector %q", asset.path, asset.darkSelector)
				}
				lightMatch := cssBlockRe(asset.lightSelector).FindStringSubmatch(body)
				if len(lightMatch) < 2 {
					t.Fatalf("%s missing light token block for selector %q", asset.path, asset.lightSelector)
				}
				for _, tok := range asset.requiredTokens {
					if !strings.Contains(darkMatch[1], tok) {
						t.Fatalf("%s dark block (%s) missing token %q", asset.path, asset.darkSelector, tok)
					}
					if !strings.Contains(lightMatch[1], tok) {
						t.Fatalf("%s light block (%s) missing token %q", asset.path, asset.lightSelector, tok)
					}
				}
				if !strings.Contains(body, "@media (prefers-reduced-motion: reduce)") {
					t.Fatalf("%s missing @media (prefers-reduced-motion: reduce)", asset.path)
				}
			case "js":
				if !strings.Contains(body, "(function (global)") || !strings.Contains(body, "})(window);") {
					t.Fatalf("%s must bind public global via window IIFE", asset.path)
				}
				globalAssign := "global." + asset.globalSymbol + " ="
				if !strings.Contains(body, globalAssign) {
					t.Fatalf("%s missing public global %q (window.%s)", asset.path, globalAssign, asset.globalSymbol)
				}
				for _, apiMethod := range asset.requiredAPIs {
					if !strings.Contains(body, apiMethod) {
						t.Fatalf("%s missing public API member %q on window.%s", asset.path, apiMethod, asset.globalSymbol)
					}
				}
			}
		})
	}

	htmlPages := []struct {
		route        string
		expectedRefs []string
	}{
		{
			route: "/",
			expectedRefs: []string{
				"/css/kpi-u098.css",
				"/css/toasts-u070.css",
				"/css/copy-u008.css",
				"/js/kpi-u098.js",
				"/js/toasts-u070.js",
				"/js/copy-u008.js",
			},
		},
		{
			route: "/module-view.html",
			expectedRefs: []string{
				"/css/toasts-u070.css",
				"/css/copy-u008.css",
				"/js/toasts-u070.js",
				"/js/copy-u008.js",
			},
		},
	}

	for _, page := range htmlPages {
		page := page
		t.Run("html"+page.route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, page.route, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d", page.route, rec.Code)
			}
			assertStrictCSPHeader(t, page.route, rec.Header())

			htmlBody := rec.Body.String()
			assertExternalScriptsOnly(t, page.route, htmlBody)

			for _, ref := range page.expectedRefs {
				versionedRe := regexp.MustCompile(`(?:href|src)="` + regexp.QuoteMeta(ref) + `(?:\?v=[^"]+)?"`)
				if !versionedRe.MatchString(htmlBody) {
					t.Fatalf("%s missing expected asset link %q", page.route, ref)
				}
			}
		})
	}
}
