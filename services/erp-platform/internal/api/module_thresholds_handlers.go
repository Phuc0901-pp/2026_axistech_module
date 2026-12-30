package api

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

func (h *Handler) ListModuleThresholds(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	tok := strings.TrimSpace(r.URL.Query().Get("module_token"))
	if !h.hasAdminOrKeyAuth(r) {
		if tok == "" {
			WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Admin session or valid X-API-Key required to list all thresholds", cid)
			return
		}
		if _, ok := h.resolveActiveModuleSession(r, tok); !ok {
			WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required to list module thresholds", cid)
			return
		}
	}
	var items []domain.ModuleAlertThreshold
	if h.tokens != nil && strings.HasPrefix(tok, security.CompositeTokenPrefix) {
		if comp, err := h.tokens.DecodeCompositeToken(tok); err == nil {
			for _, item := range h.store.ListAlertThresholds("") {
				if item.ModuleToken == tok || h.tokenCoveredByComposite(comp, item.ModuleToken) {
					items = append(items, item)
				}
			}
		} else {
			items = h.store.ListAlertThresholds(tok)
		}
	} else {
		items = h.store.ListAlertThresholds(tok)
	}
	if items == nil {
		items = []domain.ModuleAlertThreshold{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

type createThresholdRequest struct {
	ModuleToken string   `json:"module_token"`
	ModuleLabel string   `json:"module_label"`
	Metric      string   `json:"metric"`
	MinValue    *float64 `json:"min_value"`
	MaxValue    *float64 `json:"max_value"`
	Condition   string   `json:"condition"` // in_range | out_of_range
	NotifyEmail string   `json:"notify_email"`
	CooldownMin int      `json:"cooldown_min"`
}

// CreateModuleThreshold creates an email notification threshold rule for an API Module.
func (h *Handler) CreateModuleThreshold(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req createThresholdRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid threshold payload", cid)
		return
	}
	tok := strings.TrimSpace(req.ModuleToken)
	if !h.hasAdminOrKeyAuth(r) {
		if _, ok := h.resolveActiveModuleSession(r, tok); !ok {
			WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required to manage thresholds", cid)
			return
		}
	}
	metric := strings.TrimSpace(req.Metric)
	email := strings.ToLower(strings.TrimSpace(req.NotifyEmail))
	cond := strings.TrimSpace(strings.ToLower(req.Condition))
	if cond == "" {
		cond = "out_of_range"
	}
	if tok == "" || metric == "" {
		WriteProblemJSON(w, http.StatusBadRequest, "MISSING_FIELDS", "module_token and metric are required", cid)
		return
	}
	if !strings.Contains(email, "@") || !strings.Contains(email, ".") {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_EMAIL", "A valid notify_email is required", cid)
		return
	}
	if cond != "in_range" && cond != "out_of_range" {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_CONDITION", "condition must be in_range or out_of_range", cid)
		return
	}
	if req.MinValue == nil && req.MaxValue == nil {
		WriteProblemJSON(w, http.StatusBadRequest, "MISSING_BOUNDS", "At least one of min_value or max_value is required", cid)
		return
	}
	if req.MinValue != nil && req.MaxValue != nil && *req.MinValue > *req.MaxValue {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_RANGE", "min_value must be <= max_value", cid)
		return
	}
	cooldown := req.CooldownMin
	if cooldown < 1 {
		cooldown = 30
	}
	now := time.Now().UTC()
	label := strings.TrimSpace(req.ModuleLabel)
	if label == "" {
		label = h.resolveModuleLabel(tok)
	}
	rule := domain.ModuleAlertThreshold{
		ID:           "thr-" + generateID()[:10],
		ModuleToken:  tok,
		ModuleKind:   inferModuleKindFromToken(tok),
		ModuleLabel:  label,
		Metric:       metric,
		MinValue:     req.MinValue,
		MaxValue:     req.MaxValue,
		Condition:    cond,
		NotifyEmail:  email,
		CooldownMin:  cooldown,
		Enabled:      true,
		CreatedAtUTC: now,
		UpdatedAtUTC: now,
	}
	h.store.UpsertAlertThreshold(rule)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         "threshold-config",
		Action:        "THRESHOLD_CREATED",
		ResourceType:  "alert_threshold",
		ResourceID:    rule.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("%s · %s (%s) -> %s", rule.ModuleLabel, rule.Metric, rule.Condition, rule.NotifyEmail),
	})
	writeJSON(w, http.StatusCreated, rule)
}

// DeleteModuleThreshold removes an alert threshold rule by ID.
func (h *Handler) DeleteModuleThreshold(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/thresholds/"), "/")
	if !h.hasAdminOrKeyAuth(r) {
		var ownerTok string
		for _, item := range h.store.ListAlertThresholds("") {
			if item.ID == id {
				ownerTok = item.ModuleToken
				break
			}
		}
		if _, ok := h.resolveActiveModuleSession(r, ownerTok); !ok {
			WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required to delete threshold", cid)
			return
		}
	}
	if id == "" || !h.store.DeleteAlertThreshold(id) {
		WriteProblemJSON(w, http.StatusNotFound, "NOT_FOUND", "threshold rule not found", cid)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

// EvaluateAlertThresholds checks all enabled thresholds against latest telemetry and dispatches email alerts honoring cooldown.
func (h *Handler) EvaluateAlertThresholds(_ context.Context) int {
	if h == nil || h.store == nil || h.tokens == nil {
		return 0
	}
	rules := h.store.ListAlertThresholds("")
	if len(rules) == 0 {
		return 0
	}
	now := time.Now().UTC()
	triggered := 0
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if rule.LastTriggeredUTC != nil && now.Sub(*rule.LastTriggeredUTC) < time.Duration(rule.CooldownMin)*time.Minute {
			continue
		}
		val, unit, found := h.latestMetricValueForToken(rule.ModuleToken, rule.Metric)
		if !found {
			continue
		}
		inRange := true
		if rule.MinValue != nil && val < *rule.MinValue {
			inRange = false
		}
		if rule.MaxValue != nil && val > *rule.MaxValue {
			inRange = false
		}
		shouldFire := (rule.Condition == "in_range" && inRange) || (rule.Condition == "out_of_range" && !inRange)
		if !shouldFire {
			continue
		}

		condVi := "ngoài khoảng ngưỡng"
		if rule.Condition == "in_range" {
			condVi = "trong khoảng ngưỡng"
		}
		minStr := "-"
		if rule.MinValue != nil {
			minStr = fmt.Sprintf("%.2f", *rule.MinValue)
		}
		maxStr := "-"
		if rule.MaxValue != nil {
			maxStr = fmt.Sprintf("%.2f", *rule.MaxValue)
		}
		subject := fmt.Sprintf("[Cảnh báo AxisTech] %s · %s = %.2f %s", rule.ModuleLabel, rule.Metric, val, unit)
		body := fmt.Sprintf(
			`<div style="font-family:Segoe UI,Arial,sans-serif;max-width:560px;padding:18px;border:1px solid #cbd5e1;border-radius:10px;">
				<h2 style="margin:0 0 10px;color:#0f172a;">Cảnh báo ngưỡng dữ liệu</h2>
				<p><strong>Module:</strong> %s</p>
				<p><strong>Thông số:</strong> %s</p>
				<p><strong>Giá trị hiện tại:</strong> <b>%.2f %s</b> (%s: [%s .. %s])</p>
				<p style="color:#64748b;font-size:12px;">Thời gian (UTC+7): %s</p>
			</div>`,
			html.EscapeString(rule.ModuleLabel),
			html.EscapeString(rule.Metric),
			val, html.EscapeString(unit),
			html.EscapeString(condVi),
			html.EscapeString(minStr), html.EscapeString(maxStr),
			now.Add(7*time.Hour).Format("02/01/2006 15:04"),
		)
		if h.reports == nil {
			continue
		}
		mode, sendErr := h.reports.SendTransactionalEmail(rule.NotifyEmail, subject, body)
		if sendErr != nil {
			h.store.AppendAudit(domain.AuditEntry{
				ID:           "aud-" + generateID()[:12],
				TimestampUTC: now,
				Actor:        "system:threshold-evaluator",
				Action:       "THRESHOLD_ALERT_FAILED",
				ResourceType: "alert_threshold",
				ResourceID:   rule.ID,
				Details:      fmt.Sprintf("%s · %s=%.2f%s (%s) -> %s err=%s", rule.ModuleLabel, rule.Metric, val, unit, rule.Condition, rule.NotifyEmail, sendErr.Error()),
			})
			continue
		}
		h.store.MarkThresholdTriggered(rule.ID, now)
		h.store.AppendAudit(domain.AuditEntry{
			ID:           "aud-" + generateID()[:12],
			TimestampUTC: now,
			Actor:        "system:threshold-evaluator",
			Action:       "THRESHOLD_ALERT_SENT",
			ResourceType: "alert_threshold",
			ResourceID:   rule.ID,
			Details:      fmt.Sprintf("%s · %s=%.2f%s (%s) -> %s [%s]", rule.ModuleLabel, rule.Metric, val, unit, rule.Condition, rule.NotifyEmail, mode),
		})
		triggered++
	}
	return triggered
}

func (h *Handler) latestMetricValueForToken(token, metric string) (float64, string, bool) {
	switch inferModuleKindFromToken(token) {
	case "devices":
		pid, did, err := h.tokens.DecodeDeviceToken(token)
		if err != nil {
			return 0, "", false
		}
		for _, s := range h.store.GetSnapshots(pid) {
			if s.DeviceID != did {
				continue
			}
			for _, rd := range s.Readings {
				k := rd.Metric
				if rd.DepthLevel != nil && *rd.DepthLevel > 0 {
					k = fmt.Sprintf("%s_d%d", rd.Metric, *rd.DepthLevel)
				}
				if (k == metric || rd.Metric == metric) && rd.Value != nil {
					return *rd.Value, rd.Unit, true
				}
			}
		}
	case "forecast":
		pid, _, _, err := h.tokens.DecodeForecastToken(token)
		if err != nil {
			return 0, "", false
		}
		b := h.store.GetForecast(pid)
		if b == nil || len(b.MetNorway.Steps) == 0 {
			return 0, "", false
		}
		idx := b.MetNorway.CurrentStepIndex
		if idx < 0 || idx >= len(b.MetNorway.Steps) {
			idx = 0
		}
		st := b.MetNorway.Steps[idx]
		switch metric {
		case "temperature":
			if st.Temperature != nil {
				return *st.Temperature, "°C", true
			}
		case "feels_like":
			if st.FeelsLike != nil {
				return *st.FeelsLike, "°C", true
			}
		case "dew_point":
			if st.DewPoint != nil {
				return *st.DewPoint, "°C", true
			}
		case "humidity":
			if st.Humidity != nil {
				return *st.Humidity, "%", true
			}
		case "wind_speed":
			if st.WindSpeed != nil {
				return *st.WindSpeed, "km/h", true
			}
		case "pressure":
			if st.Pressure != nil {
				return *st.Pressure, "hPa", true
			}
		case "cloud_cover":
			if st.CloudCover != nil {
				return *st.CloudCover, "%", true
			}
		case "precipitation_1h":
			if st.Precipitation1h != nil {
				return *st.Precipitation1h, "mm", true
			}
		case "uv_index":
			if st.UVIndex != nil {
				return *st.UVIndex, "UV", true
			}
		}
	}
	return 0, "", false
}

