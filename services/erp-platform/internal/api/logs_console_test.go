package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func TestGUT108_OpsLogConsoleAuthRedactionAndLucianUI(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	ring := logger.NewLogRingBuffer(100)
	log := logger.NewJSONLogger(io.MultiWriter(io.Discard, ring), "INFO")
	authMgr := security.NewAuthManager("test-ops-log-secret-key")
	svc := service.NewERPService(store, &windTestBridge{}, hub, log)
	h := NewHandler(svc, store, hub, log)
	h.SetAuthManager(authMgr)
	h.SetLogDiagnostics(ring, "", "", false)

	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "ops-log-api-key",
	})

	// Emit a log line containing sensitive keys — must be redacted in /api/erp/v1/logs
	log.Info("ops probe check", "password", "clear-secret-123", "api_key", "clear-key-456", "component", "erp")

	// 1. Unauthenticated /log redirects to /login?next=/log; /api/erp/v1/logs returns 401
	pageUnauth := httptest.NewRecorder()
	router.ServeHTTP(pageUnauth, httptest.NewRequest(http.MethodGet, "/log", nil))
	if pageUnauth.Code != http.StatusFound || !strings.Contains(pageUnauth.Header().Get("Location"), "/login?next=") {
		t.Fatalf("GET /log unauth want 302 to /login, got %d loc=%q", pageUnauth.Code, pageUnauth.Header().Get("Location"))
	}
	apiUnauth := httptest.NewRecorder()
	router.ServeHTTP(apiUnauth, httptest.NewRequest(http.MethodGet, "/api/erp/v1/logs", nil))
	if apiUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/erp/v1/logs unauth want 401, got %d", apiUnauth.Code)
	}

	// 2. VIEWER session cannot access /log or /api/erp/v1/logs
	viewerCookie, err := authMgr.SignSession(&security.AuthUser{Email: "viewer@tanbaocorp.vn", Role: "VIEWER"}, 3600e9)
	if err != nil {
		t.Fatal(err)
	}
	viewerReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/logs", nil)
	viewerReq.AddCookie(&http.Cookie{Name: security.SessionCookieName, Value: viewerCookie})
	viewerRec := httptest.NewRecorder()
	router.ServeHTTP(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusForbidden {
		t.Fatalf("VIEWER GET /api/erp/v1/logs want 403, got %d", viewerRec.Code)
	}

	// 3. Valid X-API-Key returns 200 with diagnostics and redacted log entries
	apiReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/logs?limit=50", nil)
	apiReq.Header.Set("X-API-Key", "ops-log-api-key")
	apiRec := httptest.NewRecorder()
	router.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusOK {
		t.Fatalf("GET /api/erp/v1/logs with key want 200, got %d: %s", apiRec.Code, apiRec.Body.String())
	}
	bodyStr := apiRec.Body.String()
	if strings.Contains(bodyStr, "clear-secret-123") || strings.Contains(bodyStr, "clear-key-456") {
		t.Fatalf("GET /api/erp/v1/logs leaked secret: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in /api/erp/v1/logs, got: %s", bodyStr)
	}
	var out struct {
		OverallStatus string         `json:"overall_status"`
		Services      map[string]any `json:"services"`
		Count         int            `json:"count"`
	}
	if err := json.Unmarshal(apiRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal /api/erp/v1/logs: %v", err)
	}
	for _, svcKey := range []string{"go_erp", "python_bridge", "postgres_16", "smtp_alerts"} {
		if _, ok := out.Services[svcKey]; !ok {
			t.Fatalf("missing service %q in /api/erp/v1/logs", svcKey)
		}
	}
	if out.Count < 1 {
		t.Fatalf("expected at least 1 captured Go ERP log line, got %d", out.Count)
	}

	// 4. ADMIN session serves /tbsgagtech/v1/log with genuine Lucian #238 & #166 markers & MIT attribution
	adminCookie, err := authMgr.SignSession(&security.AuthUser{Email: "admin@tanbaocorp.vn", Role: "ADMIN"}, 3600e9)
	if err != nil {
		t.Fatal(err)
	}
	pageReq := httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/log", nil)
	pageReq.AddCookie(&http.Cookie{Name: security.SessionCookieName, Value: adminCookie})
	pageRec := httptest.NewRecorder()
	router.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("ADMIN GET /tbsgagtech/v1/log want 200, got %d", pageRec.Code)
	}
	htmlStr := pageRec.Body.String()
	for _, tok := range []string{"u238", "u166", "/css/log-u238-u166.css?v=", "/js/log-console.js?v="} {
		if !strings.Contains(htmlStr, tok) {
			t.Fatalf("/tbsgagtech/v1/log missing %q", tok)
		}
	}
	for _, assetPath := range []string{"/css/log-u238-u166.css", "/js/log-console.js"} {
		aRec := httptest.NewRecorder()
		router.ServeHTTP(aRec, httptest.NewRequest(http.MethodGet, assetPath, nil))
		if aRec.Code != http.StatusOK || !strings.Contains(aRec.Body.String(), "Lucian UX/UI Prompt #238") || !strings.Contains(aRec.Body.String(), "Lucian UX/UI Prompt #166") {
			t.Fatalf("asset %s missing Lucian MIT header or returned %d", assetPath, aRec.Code)
		}
	}
}
