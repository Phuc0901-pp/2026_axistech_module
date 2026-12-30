package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/logger"
)

type bridgeReadySnapshot struct {
	Status         string `json:"status"`
	Mode           string `json:"mode"`
	CircuitBreaker string `json:"circuit_breaker"`
	StateStore     string `json:"state_store"`
	SyncCount      int64  `json:"sync_count"`
	ProjectsCached int    `json:"projects_cached"`
	LastError      string `json:"last_error"`
	ProbeLatencyMs int64  `json:"probe_latency_ms"`
}

func (h *Handler) fetchBridgeDiagnostics(ctx context.Context, limit int) (bridgeReadySnapshot, []logger.LogEntry) {
	syncSt := h.store.GetSyncStatus()
	snap := bridgeReadySnapshot{
		Status:    syncSt.BridgeHealth,
		SyncCount: syncSt.SyncCount,
		LastError: syncSt.LastError,
	}
	if snap.Status == "" {
		snap.Status = "UNKNOWN"
	}
	if h.bridgeBaseURL == "" {
		return snap, nil
	}

	client := &http.Client{Timeout: 2 * time.Second}

	// Probe /health/ready
	start := time.Now()
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.bridgeBaseURL+"/health/ready", nil); err == nil {
		if resp, doErr := client.Do(req); doErr == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			_ = resp.Body.Close()
			snap.ProbeLatencyMs = time.Since(start).Milliseconds()
			var parsed bridgeReadySnapshot
			if json.Unmarshal(body, &parsed) == nil {
				if parsed.Status != "" {
					snap.Status = parsed.Status
				}
				snap.Mode = parsed.Mode
				snap.CircuitBreaker = parsed.CircuitBreaker
				snap.StateStore = parsed.StateStore
				snap.SyncCount = parsed.SyncCount
				snap.ProjectsCached = parsed.ProjectsCached
				snap.LastError = parsed.LastError
			}
			if resp.StatusCode >= 500 && snap.Status == "READY" {
				snap.Status = "DEGRADED"
			}
		} else {
			snap.Status = "DOWN"
			snap.ProbeLatencyMs = time.Since(start).Milliseconds()
			if snap.LastError == "" {
				snap.LastError = doErr.Error()
			}
		}
	}

	// Fetch recent redacted logs from Python Bridge
	var logs []logger.LogEntry
	logsURL := h.bridgeBaseURL + "/api/v1/logs?limit=" + strconv.Itoa(limit)
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, logsURL, nil); err == nil {
		if h.bridgeAPIKey != "" {
			req.Header.Set("X-API-Key", h.bridgeAPIKey)
		}
		if resp, doErr := client.Do(req); doErr == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				var parsed struct {
					Items []logger.LogEntry `json:"items"`
				}
				if json.Unmarshal(body, &parsed) == nil {
					for i := range parsed.Items {
						if parsed.Items[i].Service == "" {
							parsed.Items[i].Service = "python-bridge"
						}
					}
					logs = parsed.Items
				}
			}
		}
	}
	return snap, logs
}

func parseLogTimeUnixNano(raw string) int64 {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return t.UnixNano()
		}
	}
	return 0
}

func (h *Handler) hasVerifiedAdminOrAPIKey(r *http.Request, expectedKey string) (bool, int) {
	provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
	expected := strings.TrimSpace(expectedKey)
	if expected != "" && len(provided) == len(expected) &&
		subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1 {
		return true, http.StatusOK
	}
	claims := GetSessionClaims(r.Context())
	if claims == nil && h != nil && h.auth != nil {
		if c, ok := h.resolveAdminSession(r); ok {
			claims = c
		} else if cookie, err := r.Cookie("axs_session"); err == nil {
			if sc, ok := h.auth.VerifySession(cookie.Value); ok {
				claims = sc
			}
		}
	}
	if claims == nil {
		return false, http.StatusUnauthorized
	}
	if !strings.EqualFold(strings.TrimSpace(claims.Role), "ADMIN") {
		return false, http.StatusForbidden
	}
	return true, http.StatusOK
}

// GetSystemLogs returns live stability diagnostics for Go ERP, Python Bridge, Postgres 16,
// and SMTP alerts alongside merged redacted log entries (Admin-only or X-API-Key).
func (h *Handler) GetSystemLogs(expectedAPIKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cid := GetCorrelationID(r.Context())
		if ok, code := h.hasVerifiedAdminOrAPIKey(r, expectedAPIKey); !ok {
			if code == http.StatusForbidden {
				WriteProblemJSON(w, http.StatusForbidden, "FORBIDDEN_ROLE", "Admin role required for system logs", cid)
			} else {
				WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Admin session or valid X-API-Key required for system logs", cid)
			}
			return
		}

		limit := 300
		if q := strings.TrimSpace(r.URL.Query().Get("limit")); q != "" {
			if n, err := strconv.Atoi(q); err == nil && n > 0 {
				limit = n
			}
		}
		if limit > 600 {
			limit = 600
		}

		pctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		uptimeSec, totalReqs, err4xx, err5xx, rateLimited, avgLatMs := h.metrics.snapshotSummary()
		sseClients := 0
		if h.hub != nil {
			sseClients = h.hub.SubscriberCount()
		}

		auditOK := h.store.VerifyAuditChain()
		encOK := h.store.EncryptionEnabled()
		goLogs := h.logBuf.Entries(300)

		pgAttached, pgHealthy, pgLatencyMs := h.store.PostgresStatus(pctx)
		pgStatus := "STANDBY"
		pgNote := "Local AES-256-GCM file store"
		if pgAttached {
			if pgHealthy {
				pgStatus = "READY"
				pgNote = "PostgreSQL 16 connected"
			} else {
				pgStatus = "DEGRADED"
				pgNote = "PostgreSQL ping failed"
			}
		}

		bridgeSnap, bridgeLogs := h.fetchBridgeDiagnostics(pctx, 200)

		activeThresholds := 0
		for _, thr := range h.store.ListAlertThresholds("") {
			if thr.Enabled {
				activeThresholds++
			}
		}
		smtpStatus := "STANDBY"
		if h.smtpConfigured {
			smtpStatus = "READY"
		}

		merged := make([]logger.LogEntry, 0, len(goLogs)+len(bridgeLogs))
		merged = append(merged, goLogs...)
		merged = append(merged, bridgeLogs...)
		sort.SliceStable(merged, func(i, j int) bool {
			return parseLogTimeUnixNano(merged[i].TimestampUTC) < parseLogTimeUnixNano(merged[j].TimestampUTC)
		})
		if len(merged) > limit {
			merged = merged[len(merged)-limit:]
		}

		syncSt := h.store.GetSyncStatus()
		var lastSyncISO string
		if syncSt.LastSyncUTC != nil {
			lastSyncISO = syncSt.LastSyncUTC.UTC().Format(time.RFC3339)
		}

		overall := "OPERATIONAL"
		if bridgeSnap.Status == "DOWN" || (pgAttached && !pgHealthy) || !auditOK {
			overall = "DEGRADED"
		} else if bridgeSnap.Status == "DEGRADED" || err5xx > 0 {
			overall = "WARN"
		}

		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"checked_at_utc": time.Now().UTC().Format(time.RFC3339),
			"overall_status": overall,
			"services": map[string]any{
				"go_erp": map[string]any{
					"status":             "UP",
					"uptime_sec":         uptimeSec,
					"goroutines":         runtime.NumGoroutine(),
					"memory_mb":          float64(ms.Alloc) / (1024 * 1024),
					"sse_clients":        sseClients,
					"total_requests":     totalReqs,
					"error_4xx":          err4xx,
					"error_5xx":          err5xx,
					"rate_limited":       rateLimited,
					"avg_latency_ms":     avgLatMs,
					"audit_chain_intact": auditOK,
					"encryption_enabled": encOK,
				},
				"python_bridge": bridgeSnap,
				"postgres_16": map[string]any{
					"status":     pgStatus,
					"attached":   pgAttached,
					"healthy":    pgHealthy,
					"latency_ms": pgLatencyMs,
					"note":       pgNote,
				},
				"smtp_alerts": map[string]any{
					"status":            smtpStatus,
					"configured":        h.smtpConfigured,
					"active_thresholds": activeThresholds,
					"last_sync_utc":     lastSyncISO,
				},
			},
			"count": len(merged),
			"items": merged,
		})
	}
}
