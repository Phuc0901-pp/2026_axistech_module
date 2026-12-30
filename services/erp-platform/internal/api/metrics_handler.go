package api

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

type httpMetricKey struct {
	method string
	status int
}

type metricsRegistry struct {
	startedAt         time.Time
	mu                sync.Mutex
	requestsByStatus  map[httpMetricKey]uint64
	durationSumMicros atomic.Int64
	durationCount     atomic.Uint64
	rateLimitRejected atomic.Uint64
}

func newMetricsRegistry() *metricsRegistry {
	return &metricsRegistry{
		startedAt:        time.Now().UTC(),
		requestsByStatus: make(map[httpMetricKey]uint64),
	}
}

func (m *metricsRegistry) observeHTTP(method string, status int, dur time.Duration) {
	if m == nil {
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	key := httpMetricKey{method: method, status: status}
	m.mu.Lock()
	m.requestsByStatus[key]++
	m.mu.Unlock()
	m.durationSumMicros.Add(dur.Microseconds())
	m.durationCount.Add(1)
}

func (m *metricsRegistry) incRateLimitRejected() {
	if m == nil {
		return
	}
	m.rateLimitRejected.Add(1)
}

func (m *metricsRegistry) snapshotSummary() (uptimeSec float64, totalReqs, err4xx, err5xx, rateLimited uint64, avgLatencyMs float64) {
	if m == nil {
		return 0, 0, 0, 0, 0, 0
	}
	uptimeSec = time.Since(m.startedAt).Seconds()
	m.mu.Lock()
	for k, v := range m.requestsByStatus {
		totalReqs += v
		if k.status >= 400 && k.status < 500 {
			err4xx += v
		} else if k.status >= 500 {
			err5xx += v
		}
	}
	m.mu.Unlock()
	rateLimited = m.rateLimitRejected.Load()
	cnt := m.durationCount.Load()
	if cnt > 0 {
		avgLatencyMs = (float64(m.durationSumMicros.Load()) / 1000.0) / float64(cnt)
	}
	return uptimeSec, totalReqs, err4xx, err5xx, rateLimited, avgLatencyMs
}

func (m *metricsRegistry) formatPrometheus(sseClients int) string {
	m.mu.Lock()
	keys := make([]httpMetricKey, 0, len(m.requestsByStatus))
	snapshot := make(map[httpMetricKey]uint64, len(m.requestsByStatus))
	for k, v := range m.requestsByStatus {
		keys = append(keys, k)
		snapshot[k] = v
	}
	m.mu.Unlock()

	sort.Slice(keys, func(i, j int) bool {
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		return keys[i].status < keys[j].status
	})

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	durSumMs := float64(m.durationSumMicros.Load()) / 1000.0

	var b strings.Builder
	b.WriteString("# HELP erp_http_requests_total Total HTTP requests handled by method and status code.\n")
	b.WriteString("# TYPE erp_http_requests_total counter\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "erp_http_requests_total{method=%q,status=\"%d\"} %d\n", k.method, k.status, snapshot[k])
	}
	b.WriteString("# HELP erp_http_request_duration_ms_sum Sum of HTTP request durations in milliseconds.\n")
	b.WriteString("# TYPE erp_http_request_duration_ms_sum counter\n")
	fmt.Fprintf(&b, "erp_http_request_duration_ms_sum %.3f\n", durSumMs)
	b.WriteString("# HELP erp_http_request_duration_ms_count Count of observed HTTP requests.\n")
	b.WriteString("# TYPE erp_http_request_duration_ms_count counter\n")
	fmt.Fprintf(&b, "erp_http_request_duration_ms_count %d\n", m.durationCount.Load())
	b.WriteString("# HELP erp_rate_limit_rejected_total Total HTTP requests rejected by rate limiting.\n")
	b.WriteString("# TYPE erp_rate_limit_rejected_total counter\n")
	fmt.Fprintf(&b, "erp_rate_limit_rejected_total %d\n", m.rateLimitRejected.Load())
	b.WriteString("# HELP erp_sse_clients_active Number of active SSE event subscribers.\n")
	b.WriteString("# TYPE erp_sse_clients_active gauge\n")
	fmt.Fprintf(&b, "erp_sse_clients_active %d\n", sseClients)
	b.WriteString("# HELP go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", runtime.NumGoroutine())
	b.WriteString("# HELP go_memstats_alloc_bytes Number of bytes allocated and still in use.\n")
	b.WriteString("# TYPE go_memstats_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_alloc_bytes %d\n", ms.Alloc)
	b.WriteString("# HELP erp_uptime_seconds Process uptime in seconds since router initialization.\n")
	b.WriteString("# TYPE erp_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "erp_uptime_seconds %.3f\n", time.Since(m.startedAt).Seconds())
	return b.String()
}

func (h *Handler) metricsHandler(reg *metricsRegistry, apiKey string, resolver func(*http.Request) (*security.SessionClaims, bool)) http.HandlerFunc {
	expectedKey := strings.TrimSpace(apiKey)
	return func(w http.ResponseWriter, r *http.Request) {
		cid := GetCorrelationID(r.Context())
		providedKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
		apiKeyOK := expectedKey != "" && len(providedKey) == len(expectedKey) &&
			subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) == 1

		adminOK := false
		if !apiKeyOK {
			claims := GetSessionClaims(r.Context())
			if claims == nil && resolver != nil {
				if c, ok := resolver(r); ok {
					claims = c
				}
			}
			if claims == nil && h != nil && h.auth != nil {
				if cookie, err := r.Cookie(security.SessionCookieName); err == nil {
					if c, ok := h.auth.VerifySession(cookie.Value); ok {
						claims = c
					}
				}
			}
			adminOK = claims != nil && strings.EqualFold(strings.TrimSpace(claims.Role), "ADMIN")
		}

		if !apiKeyOK && !adminOK {
			WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Admin session or valid X-API-Key required for /metrics", cid)
			return
		}

		sseClients := 0
		if h != nil && h.hub != nil {
			sseClients = h.hub.SubscriberCount()
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(reg.formatPrometheus(sseClients)))
	}
}
