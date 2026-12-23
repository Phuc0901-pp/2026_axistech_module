package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

func parsePrometheusMetricValue(t *testing.T, body, pattern string) int64 {
	t.Helper()
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(body)
	if len(m) < 2 {
		t.Fatalf("metric pattern %q not found in:\n%s", pattern, body)
	}
	v, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		t.Fatalf("failed to parse metric value %q: %v", m[1], err)
	}
	return v
}

func TestGUT103_MetricsAndHardening(t *testing.T) {
	h, _, router := newGovWaveTestEnv(t)

	// 1. GET /metrics without auth returns 401 Problem JSON.
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /metrics expected 401, got %d: %s", unauthRec.Code, unauthRec.Body.String())
	}
	if !strings.Contains(unauthRec.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("expected application/problem+json on 401, got %q", unauthRec.Header().Get("Content-Type"))
	}

	// 2. GET /metrics with valid X-API-Key returns 200 text/plain with expected metrics.
	keyReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	keyReq.Header.Set("X-API-Key", "gov-wave-key")
	keyRec := httptest.NewRecorder()
	router.ServeHTTP(keyRec, keyReq)
	if keyRec.Code != http.StatusOK {
		t.Fatalf("API key GET /metrics expected 200, got %d: %s", keyRec.Code, keyRec.Body.String())
	}
	ct := keyRec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/plain") {
		t.Fatalf("expected text/plain Content-Type, got %q", ct)
	}
	body1 := keyRec.Body.String()
	for _, needle := range []string{
		"erp_http_requests_total",
		"erp_http_request_duration_ms_count",
		"erp_rate_limit_rejected_total",
		"erp_sse_clients_active",
		"go_goroutines",
		"go_memstats_alloc_bytes",
		"erp_uptime_seconds",
	} {
		if !strings.Contains(body1, needle) {
			t.Fatalf("/metrics output missing %q:\n%s", needle, body1)
		}
	}

	// 3. Requesting /health/live increments erp_http_requests_total{method="GET",status="200"}.
	liveRec := httptest.NewRecorder()
	router.ServeHTTP(liveRec, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if liveRec.Code != http.StatusOK {
		t.Fatalf("GET /health/live expected 200, got %d", liveRec.Code)
	}

	// 4. GET /metrics with valid Admin session cookie returns 200 and reflects incremented counter.
	if err := h.auth.RegisterUser("metrics-admin@tanbaocorp.vn", "Metrics Admin", "ADMIN", "MetricsPass!2026"); err != nil {
		t.Fatalf("register admin failed: %v", err)
	}
	adminUser, _, ok := h.auth.Authenticate(context.Background(), "metrics-admin@tanbaocorp.vn", "MetricsPass!2026")
	if !ok {
		t.Fatal("admin auth failed")
	}
	tok, err := h.auth.SignSession(adminUser, time.Hour)
	if err != nil {
		t.Fatalf("SignSession failed: %v", err)
	}
	sessReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	sessReq.AddCookie(&http.Cookie{Name: security.SessionCookieName, Value: tok})
	sessRec := httptest.NewRecorder()
	router.ServeHTTP(sessRec, sessReq)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("admin session GET /metrics expected 200, got %d: %s", sessRec.Code, sessRec.Body.String())
	}
	body2 := sessRec.Body.String()
	// Prior to /health/live: 1 request (unauth /metrics -> 401); after /health/live + API key /metrics -> 200 count >= 2.
	count200 := parsePrometheusMetricValue(t, body2, `erp_http_requests_total\{method="GET",status="200"\} (\d+)`)
	if count200 < 2 {
		t.Fatalf("expected GET 200 counter >= 2 after API-key /metrics and /health/live, got %d:\n%s", count200, body2)
	}
	count401 := parsePrometheusMetricValue(t, body2, `erp_http_requests_total\{method="GET",status="401"\} (\d+)`)
	if count401 < 1 {
		t.Fatalf("expected GET 401 counter >= 1 after unauthenticated /metrics, got %d:\n%s", count401, body2)
	}
}
