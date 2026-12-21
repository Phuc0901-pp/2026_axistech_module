package api

import (
	"context"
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

func newHardeningTestEnv(t *testing.T, rpm int) (*Handler, http.Handler) {
	t.Helper()
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gut079-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  rpm,
		RequireAPIKey: true,
		APIKey:        "gut079-test-api-key",
	})
	return h, router
}

func loginTestUser(t *testing.T, router http.Handler, email, password, remoteAddr string, headers map[string]string) (*httptest.ResponseRecorder, *http.Cookie) {
	t.Helper()
	body := `{"email":"` + email + `","password":"` + password + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.Name == security.SessionCookieName {
			return rec, c
		}
	}
	return rec, nil
}

func decodeProblemTitle(t *testing.T, body []byte) string {
	t.Helper()
	var payload struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to decode problem+json body %q: %v", string(body), err)
	}
	return payload.Title
}

func TestGUT079_PerUserRateLimitAuthRBACLockoutCSRFAndIdempotency(t *testing.T) {
	h, router := newHardeningTestEnv(t, 300)

	if err := h.auth.RegisterUser("gut079admin@tanbaocorp.vn", "GUT079 Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatal(err)
	}
	if err := h.auth.RegisterUser("gut079viewer@tanbaocorp.vn", "GUT079 Viewer", "VIEWER", "ViewerPass!2026"); err != nil {
		t.Fatal(err)
	}
	if err := h.auth.RegisterUser("gut079lock@tanbaocorp.vn", "GUT079 Lockout", "OPERATOR", "CorrectPass!2026"); err != nil {
		t.Fatal(err)
	}

	// 1. AuthN on GET (protected endpoints return 401; public version & token-scoped module routes bypass 401)
	t.Run("AuthNOnGET", func(t *testing.T) {
		for _, protectedPath := range []string{"/api/erp/v1/audit", "/api/tbsgagtech/v1/modules/catalog"} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, protectedPath, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 on unauthenticated GET %s, got %d: %s", protectedPath, rec.Code, rec.Body.String())
			}
		}

		// GET /api/erp/v1/version remains 200 OK
		verRec := httptest.NewRecorder()
		router.ServeHTTP(verRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/version", nil))
		if verRec.Code != http.StatusOK {
			t.Fatalf("expected 200 on unauthenticated GET /api/erp/v1/version, got %d: %s", verRec.Code, verRec.Body.String())
		}

		// Embeddable module HTML page remains 200 OK
		pageRec := httptest.NewRecorder()
		router.ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_demo", nil))
		if pageRec.Code != http.StatusOK {
			t.Fatalf("expected 200 on unauthenticated GET /tbsgagtech/v1/modules/devices/dev_demo, got %d: %s", pageRec.Code, pageRec.Body.String())
		}

		// Token-scoped data API bypasses API-key/session AuthN (valid token -> 200; invalid "dev_demo" -> 400 INVALID_RESOURCE_TOKEN, never 401)
		validTok, err := h.tokens.EncodeDeviceToken("p1", "d1")
		if err != nil {
			t.Fatalf("EncodeDeviceToken failed: %v", err)
		}
		tokRec := httptest.NewRecorder()
		router.ServeHTTP(tokRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+validTok, nil))
		if tokRec.Code != http.StatusOK {
			t.Fatalf("expected 200 on unauthenticated GET /api/tbsgagtech/v1/modules/devices/<valid>, got %d: %s", tokRec.Code, tokRec.Body.String())
		}

		demoAPIRec := httptest.NewRecorder()
		router.ServeHTTP(demoAPIRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_demo", nil))
		if demoAPIRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 INVALID_RESOURCE_TOKEN (not 401) on GET /api/tbsgagtech/v1/modules/devices/dev_demo, got %d: %s", demoAPIRec.Code, demoAPIRec.Body.String())
		}
		if title := decodeProblemTitle(t, demoAPIRec.Body.Bytes()); title != "INVALID_RESOURCE_TOKEN" {
			t.Fatalf("expected problem title INVALID_RESOURCE_TOKEN, got %q", title)
		}
	})

	// 2. Account Lockout 423 after 3 wrong password attempts
	t.Run("AccountLockout423", func(t *testing.T) {
		for attempt := 1; attempt <= 3; attempt++ {
			rec, _ := loginTestUser(t, router, "gut079lock@tanbaocorp.vn", "WrongPass!", "127.0.0.1:41000", nil)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("attempt %d: expected 401, got %d: %s", attempt, rec.Code, rec.Body.String())
			}
		}
		lockRec, _ := loginTestUser(t, router, "gut079lock@tanbaocorp.vn", "CorrectPass!2026", "127.0.0.1:41000", nil)
		if lockRec.Code != http.StatusLocked {
			t.Fatalf("4th attempt: expected 423 Locked, got %d: %s", lockRec.Code, lockRec.Body.String())
		}
		if lockRec.Header().Get("Retry-After") == "" {
			t.Fatal("expected non-empty Retry-After header on 423 Locked response")
		}
	})

	// 3. Secure Cookie when X-Forwarded-Proto: https
	var adminCookie *http.Cookie
	t.Run("SecureCookieOnHTTPS", func(t *testing.T) {
		rec, cookie := loginTestUser(
			t,
			router,
			"gut079admin@tanbaocorp.vn",
			"AdminPass!2026",
			"127.0.0.1:41001",
			map[string]string{"X-Forwarded-Proto": "https"},
		)
		if rec.Code != http.StatusOK || cookie == nil {
			t.Fatalf("expected 200 and axistech_session cookie, got %d: %s", rec.Code, rec.Body.String())
		}
		if !cookie.Secure {
			t.Fatal("expected Secure attribute on axistech_session cookie when X-Forwarded-Proto=https")
		}
		if !cookie.HttpOnly {
			t.Fatal("expected HttpOnly attribute on axistech_session cookie")
		}
		adminCookie = cookie
	})

	// 4. CSRF Origin Guard
	t.Run("CSRFOriginGuard", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/erp/v1/sync/now", nil)
		req.Host = "erp.tanbaocorp.vn"
		req.Header.Set("Origin", "https://evil.example")
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for mismatched Origin, got %d: %s", rec.Code, rec.Body.String())
		}
		if title := decodeProblemTitle(t, rec.Body.Bytes()); title != "CSRF_ORIGIN_MISMATCH" {
			t.Fatalf("expected CSRF_ORIGIN_MISMATCH, got %q", title)
		}
	})

	// 5. RBAC VIEWER Deny on mutation
	t.Run("RBACViewerDeny", func(t *testing.T) {
		recLogin, viewerCookie := loginTestUser(t, router, "gut079viewer@tanbaocorp.vn", "ViewerPass!2026", "127.0.0.1:41002", nil)
		if recLogin.Code != http.StatusOK || viewerCookie == nil {
			t.Fatalf("viewer login failed: %d %s", recLogin.Code, recLogin.Body.String())
		}
		req := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"viewer-attempt"}`))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(viewerCookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for VIEWER POST /api/erp/v1/tokens/rotate, got %d: %s", rec.Code, rec.Body.String())
		}
		if title := decodeProblemTitle(t, rec.Body.Bytes()); title != "FORBIDDEN_ROLE" {
			t.Fatalf("expected FORBIDDEN_ROLE, got %q", title)
		}
	})

	// 6. Per-User Rate Limit Isolation behind identical loopback RemoteAddr
	t.Run("PerUserRateLimitIsolation", func(t *testing.T) {
		rlHandler, rlRouter := newHardeningTestEnv(t, 2)
		if err := rlHandler.auth.RegisterUser("gut079opa@tanbaocorp.vn", "Operator A", "OPERATOR", "OpPass!2026"); err != nil {
			t.Fatal(err)
		}
		if err := rlHandler.auth.RegisterUser("gut079opb@tanbaocorp.vn", "Operator B", "OPERATOR", "OpPass!2026"); err != nil {
			t.Fatal(err)
		}

		// Two logins fit within the shared ip:127.0.0.1 limit of 2 and do not consume user:<email> buckets.
		recA, cookieA := loginTestUser(t, rlRouter, "gut079opa@tanbaocorp.vn", "OpPass!2026", "127.0.0.1:50000", nil)
		if recA.Code != http.StatusOK || cookieA == nil {
			t.Fatalf("operator A login failed: %d %s", recA.Code, recA.Body.String())
		}
		recB, cookieB := loginTestUser(t, rlRouter, "gut079opb@tanbaocorp.vn", "OpPass!2026", "127.0.0.1:50000", nil)
		if recB.Code != http.StatusOK || cookieB == nil {
			t.Fatalf("operator B login failed: %d %s", recB.Code, recB.Body.String())
		}

		for i := 1; i <= 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/api/erp/v1/audit", nil)
			req.RemoteAddr = "127.0.0.1:50000"
			req.AddCookie(cookieA)
			rec := httptest.NewRecorder()
			rlRouter.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("operator A req %d: expected 200, got %d: %s", i, rec.Code, rec.Body.String())
			}
		}

		reqA3 := httptest.NewRequest(http.MethodGet, "/api/erp/v1/audit", nil)
		reqA3.RemoteAddr = "127.0.0.1:50000"
		reqA3.AddCookie(cookieA)
		recA3 := httptest.NewRecorder()
		rlRouter.ServeHTTP(recA3, reqA3)
		if recA3.Code != http.StatusTooManyRequests {
			t.Fatalf("operator A req 3: expected 429, got %d: %s", recA3.Code, recA3.Body.String())
		}
		if recA3.Header().Get("Retry-After") == "" {
			t.Fatal("expected Retry-After header on 429 response")
		}

		// Operator B behind the exact same RemoteAddr must still succeed (200 OK).
		reqB1 := httptest.NewRequest(http.MethodGet, "/api/erp/v1/audit", nil)
		reqB1.RemoteAddr = "127.0.0.1:50000"
		reqB1.AddCookie(cookieB)
		recB1 := httptest.NewRecorder()
		rlRouter.ServeHTTP(recB1, reqB1)
		if recB1.Code != http.StatusOK {
			t.Fatalf("operator B req 1: expected 200 despite operator A hitting 429, got %d: %s", recB1.Code, recB1.Body.String())
		}
	})

	// 7. Idempotency-Key Replay on POST /api/erp/v1/tokens/rotate
	t.Run("IdempotencyKeyReplay", func(t *testing.T) {
		genBefore := h.tokens.GetPolicy().Generation
		const idemKey = "gut079-rotate-idem-001"

		req1 := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"idem-test"}`))
		req1.Header.Set("Content-Type", "application/json")
		req1.Header.Set("Idempotency-Key", idemKey)
		req1.AddCookie(adminCookie)
		rec1 := httptest.NewRecorder()
		router.ServeHTTP(rec1, req1)
		if rec1.Code != http.StatusOK {
			t.Fatalf("first rotate expected 200, got %d: %s", rec1.Code, rec1.Body.String())
		}
		if rec1.Header().Get("X-Idempotent-Replay") != "" {
			t.Fatalf("first rotate should not be marked replayed, got %q", rec1.Header().Get("X-Idempotent-Replay"))
		}
		genAfterFirst := h.tokens.GetPolicy().Generation
		if genAfterFirst != genBefore+1 {
			t.Fatalf("expected generation to advance from %d to %d, got %d", genBefore, genBefore+1, genAfterFirst)
		}

		req2 := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"idem-test"}`))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("Idempotency-Key", idemKey)
		req2.AddCookie(adminCookie)
		rec2 := httptest.NewRecorder()
		router.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("replayed rotate expected 200, got %d: %s", rec2.Code, rec2.Body.String())
		}
		if rec2.Header().Get("X-Idempotent-Replay") != "true" {
			t.Fatalf("expected X-Idempotent-Replay=true on second request, got %q", rec2.Header().Get("X-Idempotent-Replay"))
		}
		if rec2.Body.String() != rec1.Body.String() {
			t.Fatalf("expected identical cached body on replay:\nfirst:  %s\nsecond: %s", rec1.Body.String(), rec2.Body.String())
		}
		if genAfterSecond := h.tokens.GetPolicy().Generation; genAfterSecond != genAfterFirst {
			t.Fatalf("idempotent replay rotated tokens twice: expected gen %d, got %d", genAfterFirst, genAfterSecond)
		}
	})
}
