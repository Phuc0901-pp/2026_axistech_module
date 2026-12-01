package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

type tokenPolicyUpdateReq struct {
	TTLDays           int  `json:"ttl_days"`
	AutoRotateEnabled bool `json:"auto_rotate_enabled"`
}

type tokenRotateReq struct {
	Reason string `json:"reason"`
}

func (h *Handler) resolveSessionActor(r *http.Request) string {
	if h != nil && h.auth != nil && r != nil {
		if cookie, err := r.Cookie(security.SessionCookieName); err == nil {
			if claims, ok := h.auth.VerifySession(cookie.Value); ok && strings.TrimSpace(claims.Email) != "" {
				return strings.TrimSpace(claims.Email)
			}
		}
	}
	return "admin-api"
}

func (h *Handler) GetTokensPolicy(w http.ResponseWriter, r *http.Request) {
	if rotated, _, ev := h.tokens.CheckAndAutoRotate(time.Now().UTC()); rotated && ev != nil {
		h.store.AppendAudit(domain.AuditEntry{
			ID:            "aud-" + generateID()[:12],
			TimestampUTC:  ev.RotatedAtUTC,
			Actor:         ev.Actor,
			Action:        "TOKEN_ROTATED_AUTO_TTL",
			ResourceType:  "token_policy",
			ResourceID:    fmt.Sprintf("gen-%d", ev.Generation),
			CorrelationID: GetCorrelationID(r.Context()),
			Details:       ev.Reason,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"policy":  h.tokens.GetPolicy(),
		"history": h.tokens.ListHistory(),
	})
}

func (h *Handler) PostTokensPolicy(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req tokenPolicyUpdateReq
	if r.Body == nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Missing token policy payload", cid)
		return
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid token policy JSON payload", cid)
		return
	}
	if req.TTLDays < 0 || req.TTLDays > 365 {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_TTL_DAYS", "ttl_days must be between 0 and 365", cid)
		return
	}

	actor := h.resolveSessionActor(r)
	pol := h.tokens.UpdatePolicy(req.TTLDays, req.AutoRotateEnabled, actor)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  time.Now().UTC(),
		Actor:         actor,
		Action:        "TOKEN_POLICY_UPDATED",
		ResourceType:  "token_policy",
		ResourceID:    fmt.Sprintf("gen-%d", pol.Generation),
		CorrelationID: cid,
		Details:       fmt.Sprintf("ttl_days=%d auto_rotate_enabled=%v", pol.TTLDays, pol.AutoRotateEnabled),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"policy": pol,
	})
}

func (h *Handler) PostTokensRotate(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req tokenRotateReq
	if r.Body != nil {
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req)
		if err != nil && !errors.Is(err, io.EOF) {
			WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid token rotate JSON payload", cid)
			return
		}
	}

	actor := h.resolveSessionActor(r)
	pol, ev := h.tokens.RotateManual(actor, req.Reason)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  ev.RotatedAtUTC,
		Actor:         actor,
		Action:        "TOKEN_ROTATED_MANUAL",
		ResourceType:  "token_policy",
		ResourceID:    fmt.Sprintf("gen-%d", pol.Generation),
		CorrelationID: cid,
		Details:       ev.Reason,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"policy": pol,
		"event":  ev,
	})
}

func parseAccessParam(r *http.Request, key string, omittedFallback, invalidFallback, minVal, maxVal int) int {
	if r == nil {
		return omittedFallback
	}
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return omittedFallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < minVal {
		return invalidFallback
	}
	if maxVal > 0 && v > maxVal {
		return maxVal
	}
	return v
}

func (h *Handler) GetAccessSummary(w http.ResponseWriter, r *http.Request) {
	defaultPage, defaultPageSize := 1, 10
	if r != nil {
		defaultPage, defaultPageSize = parsePageParams(r, 10)
	}
	q := service.AccessSummaryQuery{
		DevicesPage:     parseAccessParam(r, "devices_page", defaultPage, 1, 1, 0),
		DevicesPageSize: parseAccessParam(r, "devices_page_size", defaultPageSize, 10, 1, 100),
		LogsPage:        parseAccessParam(r, "logs_page", defaultPage, 1, 1, 0),
		LogsPageSize:    parseAccessParam(r, "logs_page_size", defaultPageSize, 10, 1, 100),
	}
	writeJSON(w, http.StatusOK, h.access.GetPaginatedSummary(q))
}

func (h *Handler) GetAccessDevices(w http.ResponseWriter, r *http.Request) {
	page, pageSize := 1, 10
	if r != nil {
		page, pageSize = parsePageParams(r, 10)
	}
	devices, meta := h.access.GetPaginatedDevices(page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"devices":    devices,
		"pagination": meta,
	})
}

func (h *Handler) GetAccessLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := 1, 10
	if r != nil {
		page, pageSize = parsePageParams(r, 10)
	}
	logs, meta := h.access.GetPaginatedLogs(page, pageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"logs":       logs,
		"pagination": meta,
	})
}

func (h *Handler) GetDailyReports(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":            h.reports.Mode(),
		"recipient_email": h.reports.RecipientEmail(),
		"schedule_vn":     fmt.Sprintf("%02d:00 UTC+7", h.reports.ReportHourVN()),
		"reports":         h.reports.ListReports(),
	})
}

func (h *Handler) PostDailyReportSendNow(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	actor := h.resolveSessionActor(r)
	rep := h.reports.GenerateAndDispatch(r.Context(), actor)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  rep.SentAtUTC,
		Actor:         actor,
		Action:        "DAILY_REPORT_TRIGGERED",
		ResourceType:  "daily_report",
		ResourceID:    rep.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("mode=%s recipient=%s hits=%d", rep.DeliveryMode, rep.RecipientEmail, rep.TotalHits),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"mode":   h.reports.Mode(),
		"report": rep,
	})
}
