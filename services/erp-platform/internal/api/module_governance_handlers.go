package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHexToken(bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func inferModuleKindFromToken(tok string) string {
	switch {
	case strings.HasPrefix(tok, security.CompositeTokenPrefix):
		return "composite"
	case strings.HasPrefix(tok, security.ForecastTokenPrefix):
		return "forecast"
	default:
		return "devices"
	}
}

func (h *Handler) resolveAdminSession(r *http.Request) (*security.SessionClaims, bool) {
	if h == nil || h.auth == nil {
		return nil, false
	}
	cookie, err := r.Cookie(security.SessionCookieName)
	if err != nil {
		return nil, false
	}
	claims, ok := h.auth.VerifySession(cookie.Value)
	if !ok || !strings.EqualFold(claims.Role, "ADMIN") {
		return nil, false
	}
	return claims, true
}

func (h *Handler) hasAdminOrKeyAuth(r *http.Request) bool {
	_, ok := h.resolveAdminSession(r)
	return ok
}

func (h *Handler) tokenCoveredByComposite(comp *security.CompositeTokenClaims, targetToken string) bool {
	if h == nil || h.tokens == nil || comp == nil || targetToken == "" {
		return false
	}
	switch {
	case strings.HasPrefix(targetToken, security.DeviceTokenPrefix):
		pid, did, err := h.tokens.DecodeDeviceToken(targetToken)
		if err != nil {
			return false
		}
		for _, ref := range comp.Devices {
			if ref.ProjectID == pid && ref.DeviceID == did {
				return true
			}
		}
	case strings.HasPrefix(targetToken, security.ForecastTokenPrefix):
		pid, lat, lon, err := h.tokens.DecodeForecastToken(targetToken)
		if err != nil {
			return false
		}
		for _, ref := range comp.Forecasts {
			if ref.ProjectID == pid && math.Abs(ref.Latitude-lat) < 1e-4 && math.Abs(ref.Longitude-lon) < 1e-4 {
				return true
			}
		}
	}
	return false
}

func (h *Handler) moduleSessionCoversToken(claims *security.ModuleSessionClaims, targetToken string) bool {
	if claims == nil {
		return false
	}
	if targetToken == "" || claims.ModuleToken == targetToken {
		return true
	}
	if h != nil && h.tokens != nil && strings.HasPrefix(claims.ModuleToken, security.CompositeTokenPrefix) {
		if comp, err := h.tokens.DecodeCompositeToken(claims.ModuleToken); err == nil {
			return h.tokenCoveredByComposite(comp, targetToken)
		}
	}
	return false
}

func (h *Handler) resolveActiveModuleSession(r *http.Request, moduleToken string) (*security.ModuleSessionClaims, bool) {
	if h == nil || h.auth == nil {
		return nil, false
	}
	cookie, err := r.Cookie(security.ModuleSessionCookieName)
	if err != nil {
		return nil, false
	}
	claims, ok := h.auth.VerifyModuleSession(cookie.Value)
	if !ok {
		return nil, false
	}
	if !h.moduleSessionCoversToken(claims, moduleToken) {
		return nil, false
	}
	u, exists := h.store.GetModuleUserByID(claims.UserID)
	if !exists || u.Status != "ACTIVE" {
		return nil, false
	}
	now := time.Now().UTC()
	if u.LastActivityAtUTC == nil || now.Sub(*u.LastActivityAtUTC) >= time.Minute {
		u.LastActivityAtUTC = &now
		h.store.UpsertModuleUser(u)
	}
	return claims, true
}

func (h *Handler) resolveModuleLabel(moduleToken string) string {
	switch inferModuleKindFromToken(moduleToken) {
	case "composite":
		if claims, err := h.tokens.DecodeCompositeToken(moduleToken); err == nil && strings.TrimSpace(claims.Title) != "" {
			return claims.Title
		}
	case "forecast":
		if pid, _, _, err := h.tokens.DecodeForecastToken(moduleToken); err == nil {
			if b := h.store.GetForecast(pid); b != nil && b.MetNorway.Location != nil && b.MetNorway.Location.Name != "" {
				return b.MetNorway.Location.Name
			}
			return pid + " Forecast"
		}
	default:
		if pid, did, err := h.tokens.DecodeDeviceToken(moduleToken); err == nil {
			for _, d := range h.store.GetDevices(pid) {
				if d.ID == did && d.Name != "" {
					return d.Name
				}
			}
		}
	}
	return tokenShortLabel(moduleToken, "api-module")
}

// ListSavedComposites returns paginated saved composite API modules (default 3/page).
func (h *Handler) ListSavedComposites(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePageParams(r, 3)
	all := h.store.ListSavedComposites()
	total := len(all)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": all[start:end],
		"pagination": domain.PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			TotalCount: total,
			TotalPages: totalPages,
		},
	})
}

type saveComparePairsRequest struct {
	ModuleToken string                        `json:"module_token"`
	Pairs       []domain.CompositeComparePair `json:"pairs"`
}

// SaveCompositeComparePairs persists comparison pairings for a composite API module.
func (h *Handler) SaveCompositeComparePairs(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req saveComparePairsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid compare pairs payload", cid)
		return
	}
	tok := strings.TrimSpace(req.ModuleToken)
	claims, err := h.tokens.DecodeCompositeToken(tok)
	if err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_COMPOSITE_TOKEN", err.Error(), cid)
		return
	}
	if !h.hasAdminOrKeyAuth(r) && strings.TrimSpace(r.Header.Get("X-API-Key")) == "" {
		if _, ok := h.resolveActiveModuleSession(r, tok); !ok {
			WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required to save comparison pairs", cid)
			return
		}
	}
	clean := make([]domain.CompositeComparePair, 0, len(req.Pairs))
	for _, p := range req.Pairs {
		if len(clean) >= 50 {
			break
		}
		sa := strings.TrimSpace(p.SourceA)
		ma := strings.TrimSpace(p.MetricA)
		sb := strings.TrimSpace(p.SourceB)
		mb := strings.TrimSpace(p.MetricB)
		if sa == "" || ma == "" || sb == "" || mb == "" {
			continue
		}
		pid := strings.TrimSpace(p.ID)
		if pid == "" {
			pid = "ecmp-" + generateID()[:10]
		}
		clean = append(clean, domain.CompositeComparePair{
			ID:      pid,
			SourceA: sa,
			MetricA: ma,
			SourceB: sb,
			MetricB: mb,
		})
	}
	now := time.Now().UTC()
	if _, ok := h.store.UpdateSavedCompositeComparePairs(tok, clean); !ok {
		title := strings.TrimSpace(claims.Title)
		if title == "" {
			title = tokenShortLabel(tok, "API Tổng hợp")
		}
		h.store.UpsertSavedComposite(domain.SavedCompositeModule{
			ID:            "cmpcfg-" + generateID()[:10],
			Title:         title,
			Token:         tok,
			DeviceCount:   len(claims.Devices),
			ForecastCount: len(claims.Forecasts),
			ComparePairs:  clean,
			APIURL:        "/api/tbsgagtech/v1/modules/composite/" + tok,
			UIURL:         "/tbsgagtech/v1/modules/composite/" + tok,
			EmbedURL:      "/tbsgagtech/v1/modules/composite/" + tok + "?embed=1",
			CreatedBy:     "admin",
			CreatedAtUTC:  now,
			UpdatedAtUTC:  now,
		})
	}
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         "compare-config",
		Action:        "COMPOSITE_COMPARE_PAIRS_SAVED",
		ResourceType:  "saved_composite",
		ResourceID:    tok,
		CorrelationID: cid,
		Details:       fmt.Sprintf("Saved %d comparison pairs for %s", len(clean), h.resolveModuleLabel(tok)),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"saved":         true,
		"module_token":  tok,
		"compare_pairs": clean,
		"count":         len(clean),
	})
}

// DeleteSavedComposite removes a saved composite module by ID.
func (h *Handler) DeleteSavedComposite(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/composite/saved/"), "/")
	if id == "" || !h.store.DeleteSavedComposite(id) {
		WriteProblemJSON(w, http.StatusNotFound, "NOT_FOUND", "saved composite module not found", cid)
		return
	}
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  time.Now().UTC(),
		Actor:         "api-module-builder",
		Action:        "COMPOSITE_MODULE_DELETED",
		ResourceType:  "composite_module",
		ResourceID:    id,
		CorrelationID: cid,
		Details:       "Deleted saved composite configuration",
	})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

// GetModulesAuditSummary aggregates published API module counts, total hits, unique IPs, and paginated IP table (default 5/page).
func (h *Handler) GetModulesAuditSummary(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePageParams(r, 5)
	pubDevices := 0
	pubForecasts := 0
	for _, p := range h.store.GetProjects() {
		devs := h.store.GetDevices(p.ID)
		pubDevices += len(devs)
		bundle := h.store.GetForecast(p.ID)
		_, lat, lon, _, _ := resolveForecastPoint(bundle, devs)
		if lat != nil && lon != nil {
			pubForecasts++
		}
	}
	pubComposites := len(h.store.ListSavedComposites())
	ipRows, totalHits, uniqueIPs, meta := h.access.ListIPAccessSummary(page, pageSize)

	writeJSON(w, http.StatusOK, map[string]any{
		"published_devices":    pubDevices,
		"published_forecasts":  pubForecasts,
		"published_composites": pubComposites,
		"published_total":      pubDevices + pubForecasts + pubComposites,
		"total_access_hits":    totalHits,
		"unique_ip_count":      uniqueIPs,
		"ip_rows":              ipRows,
		"pagination":           meta,
	})
}

// ListModuleThresholds returns configured alert thresholds for a module_token (including child tokens for composites).
func (h *Handler) ListModuleThresholds(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.URL.Query().Get("module_token"))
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
	if !h.hasAdminOrKeyAuth(r) && strings.TrimSpace(r.Header.Get("X-API-Key")) == "" {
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
	if !h.hasAdminOrKeyAuth(r) && strings.TrimSpace(r.Header.Get("X-API-Key")) == "" {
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
		mode, _ := h.reports.SendTransactionalEmail(rule.NotifyEmail, subject, body)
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

type registerModuleUserRequest struct {
	ModuleToken string `json:"module_token"`
	Email       string `json:"email"`
	FullName    string `json:"full_name"`
	Password    string `json:"password"`
}

func (h *Handler) buildActivationEmailHTML(r *http.Request, u domain.ModuleUserAccount, rawToken, initialPassword string) (string, string) {
	scheme := "http"
	if isHTTPSRequest(r) {
		scheme = "https"
	}
	host := "127.0.0.1:8088"
	if r != nil && strings.TrimSpace(r.Host) != "" {
		host = r.Host
	}
	activateURL := fmt.Sprintf("%s://%s/tbsgagtech/v1/activate?token=%s", scheme, host, rawToken)
	pagePath := "/tbsgagtech/v1/modules/devices/" + u.ModuleToken
	switch u.ModuleKind {
	case "composite":
		pagePath = "/tbsgagtech/v1/modules/composite/" + u.ModuleToken
	case "forecast":
		pagePath = "/tbsgagtech/v1/modules/forecast/" + u.ModuleToken
	}
	pageURL := fmt.Sprintf("%s://%s%s", scheme, host, pagePath)
	subject := fmt.Sprintf("[AxisTech] Kích hoạt tài khoản truy cập — %s (Hiệu lực 24 giờ)", u.ModuleLabel)
	pwRow := `<p style="margin:6px 0 0;font-size:13px;color:#334155;"><strong>Mật khẩu:</strong> Giữ nguyên mật khẩu bạn đã đăng ký trước đó.</p>`
	if initialPassword != "" {
		pwRow = fmt.Sprintf(
			`<p style="margin:6px 0 0;font-size:13px;color:#0f172a;"><strong>Mật khẩu ban đầu:</strong> <code style="display:inline-block;padding:2px 8px;background:#e2e8f0;border-radius:4px;font-family:Consolas,monospace;font-size:13px;color:#0f172a;">%s</code></p>`,
			html.EscapeString(initialPassword),
		)
	}
	body := fmt.Sprintf(
		`<div style="font-family:Segoe UI,Arial,sans-serif;max-width:560px;padding:20px;border:1px solid #cbd5e1;border-radius:12px;">
			<h2 style="margin:0 0 10px;color:#0f172a;">Xác nhận kích hoạt tài khoản</h2>
			<p>Xin chào <strong>%s</strong>,</p>
			<p>Bạn vừa đăng ký truy cập vào trang API: <strong>%s</strong>.</p>
			<div style="margin:14px 0;padding:12px 14px;background:#f8fafc;border:1px solid #cbd5e1;border-radius:8px;">
				<p style="margin:0;font-size:13px;color:#0f172a;"><strong>Email đăng nhập:</strong> %s</p>
				%s
				<p style="margin:8px 0 0;font-size:12px;color:#475569;">Ở lần đăng nhập đầu tiên, bạn có thể đổi sang mật khẩu mới của riêng mình.</p>
			</div>
			<p>Nhấn nút bên dưới để kích hoạt tài khoản (liên kết có hiệu lực trong <strong>24 giờ</strong>, chỉ sử dụng 1 lần):</p>
			<p style="margin:18px 0;"><a href="%s" style="display:inline-block;padding:10px 18px;background:#15803d;color:#ffffff;text-decoration:none;border-radius:8px;font-weight:700;">Kích hoạt tài khoản</a></p>
			<p style="font-size:12px;color:#334155;">Liên kết trang API: <a href="%s" style="color:#15803d;">%s</a></p>
			<p style="color:#64748b;font-size:12px;">Hết hạn lúc (UTC+7): %s</p>
		</div>`,
		html.EscapeString(u.FullName),
		html.EscapeString(u.ModuleLabel),
		html.EscapeString(u.Email),
		pwRow,
		html.EscapeString(activateURL),
		html.EscapeString(pageURL),
		html.EscapeString(pageURL),
		u.ActivationExpiresAtUTC.Add(7*time.Hour).Format("02/01/2006 15:04"),
	)
	return subject, body
}

func (h *Handler) sendActivationEmail(r *http.Request, u domain.ModuleUserAccount, rawToken, initialPassword string) (string, string) {
	subject, body := h.buildActivationEmailHTML(r, u, rawToken, initialPassword)
	mode, _ := h.reports.SendTransactionalEmail(u.Email, subject, body)
	preview := ""
	if mode == "DRY_RUN_PREVIEW" {
		preview = "/tbsgagtech/v1/activate?token=" + rawToken
	}
	return mode, preview
}

// PostModuleUserRegister registers an email/password account scoped to one API Page and emails a 24h activation link.
func (h *Handler) PostModuleUserRegister(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req registerModuleUserRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid registration payload", cid)
		return
	}
	tok := strings.TrimSpace(req.ModuleToken)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	fullName := strings.TrimSpace(req.FullName)
	if fullName == "" {
		fullName = email
	}
	if tok == "" {
		WriteProblemJSON(w, http.StatusBadRequest, "MISSING_MODULE_TOKEN", "module_token is required", cid)
		return
	}
	if !strings.Contains(email, "@") || !strings.Contains(email, ".") {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_EMAIL", "Please provide a valid email address", cid)
		return
	}
	if len(req.Password) < 8 {
		WriteProblemJSON(w, http.StatusBadRequest, "WEAK_PASSWORD", "Password must be at least 8 characters", cid)
		return
	}

	if existing, ok := h.store.GetModuleUserByModuleAndEmail(tok, email); ok && existing.Status == "ACTIVE" {
		WriteProblemJSON(w, http.StatusConflict, "EMAIL_EXISTS", "Email is already registered and active for this API Page", cid)
		return
	}

	rawAct, err := randomHexToken(32)
	if err != nil {
		WriteProblemJSON(w, http.StatusInternalServerError, "TOKEN_GEN_ERROR", "Could not generate activation token", cid)
		return
	}
	pwHash, err := security.HashPasswordPBKDF2(req.Password)
	if err != nil {
		WriteProblemJSON(w, http.StatusInternalServerError, "HASH_ERROR", "Could not hash password", cid)
		return
	}
	now := time.Now().UTC()
	u := domain.ModuleUserAccount{
		ID:                     "mu-" + generateID()[:10],
		ModuleToken:            tok,
		ModuleKind:             inferModuleKindFromToken(tok),
		ModuleLabel:            h.resolveModuleLabel(tok),
		Email:                  email,
		FullName:               fullName,
		PasswordHash:           pwHash,
		MustChangePassword:     true,
		Status:                 "PENDING_ACTIVATION",
		ActivationTokenHash:    sha256Hex(rawAct),
		ActivationExpiresAtUTC: now.Add(24 * time.Hour),
		CreatedAtUTC:           now,
	}
	if existing, ok := h.store.GetModuleUserByModuleAndEmail(tok, email); ok {
		u.ID = existing.ID
	}
	h.store.UpsertModuleUser(u)

	mode, previewURL := h.sendActivationEmail(r, u, rawAct, req.Password)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         email,
		Action:        "MODULE_USER_REGISTERED",
		ResourceType:  "module_user",
		ResourceID:    u.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("%s · %s [%s]", u.ModuleLabel, email, mode),
	})

	resp := map[string]any{
		"id":              u.ID,
		"email":           u.Email,
		"status":          u.Status,
		"expires_at_utc":  u.ActivationExpiresAtUTC.Format(time.RFC3339),
		"delivery_mode":   mode,
		"message":         "Đăng ký thành công. Vui lòng kiểm tra email để kích hoạt tài khoản trong vòng 24 giờ.",
	}
	if previewURL != "" {
		resp["activation_preview_url"] = previewURL
	}
	writeJSON(w, http.StatusCreated, resp)
}

// GetActivateModuleUser verifies a 1-time 24h email activation link and renders a clean confirmation page.
func (h *Handler) GetActivateModuleUser(w http.ResponseWriter, r *http.Request) {
	rawTok := strings.TrimSpace(r.URL.Query().Get("token"))
	renderPage := func(status int, title, msg, linkHref, linkLabel string, ok bool) {
		accent := "#dc2626"
		if ok {
			accent = "#15803d"
		}
		btn := ""
		if linkHref != "" {
			btn = fmt.Sprintf(`<a href="%s" style="display:inline-block;margin-top:16px;padding:10px 18px;border-radius:8px;background:%s;color:#ffffff;text-decoration:none;font-weight:700;">%s</a>`,
				html.EscapeString(linkHref), accent, html.EscapeString(linkLabel))
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `<!DOCTYPE html><html lang="vi"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title></head><body style="margin:0;min-height:100vh;display:grid;place-items:center;background:#080d0b;color:#f1f5f3;font-family:Segoe UI,system-ui,sans-serif;"><div style="max-width:460px;width:calc(100%% - 32px);padding:26px;border-radius:14px;background:#101915;border:1px solid #22352c;text-align:center;"><h1 style="margin:0 0 10px;font-size:1.3rem;color:%s;">%s</h1><p style="margin:0;line-height:1.55;color:#cbd5e1;font-size:0.92rem;">%s</p>%s</div></body></html>`,
			html.EscapeString(title), accent, html.EscapeString(title), html.EscapeString(msg), btn)
	}
	if rawTok == "" {
		renderPage(http.StatusBadRequest, "Liên kết không hợp lệ", "Thiếu mã kích hoạt tài khoản.", "", "", false)
		return
	}
	hash := sha256Hex(rawTok)
	u, ok := h.store.GetModuleUserByActivationHash(hash)
	if !ok {
		renderPage(http.StatusNotFound, "Liên kết đã sử dụng hoặc không tồn tại", "Vui lòng đăng ký lại hoặc yêu cầu quản trị viên gửi lại email kích hoạt.", "", "", false)
		return
	}
	now := time.Now().UTC()
	if now.After(u.ActivationExpiresAtUTC) {
		u.Status = "EXPIRED"
		u.ActivationTokenHash = ""
		h.store.UpsertModuleUser(u)
		renderPage(http.StatusGone, "Liên kết kích hoạt đã hết hạn (24 giờ)", "Tài khoản chưa được kích hoạt kịp thời. Vui lòng đăng ký lại hoặc nhờ quản trị viên cấp lại liên kết mới.", "", "", false)
		return
	}
	u.Status = "ACTIVE"
	u.ActivatedAtUTC = &now
	u.ActivationTokenHash = ""
	h.store.UpsertModuleUser(u)
	h.store.AppendAudit(domain.AuditEntry{
		ID:           "aud-" + generateID()[:12],
		TimestampUTC: now,
		Actor:        u.Email,
		Action:       "MODULE_USER_ACTIVATED",
		ResourceType: "module_user",
		ResourceID:   u.ID,
		Details:      fmt.Sprintf("Activated account for %s", u.ModuleLabel),
	})
	backPath := "/tbsgagtech/v1/modules/devices/" + u.ModuleToken
	switch u.ModuleKind {
	case "composite":
		backPath = "/tbsgagtech/v1/modules/composite/" + u.ModuleToken
	case "forecast":
		backPath = "/tbsgagtech/v1/modules/forecast/" + u.ModuleToken
	}
	renderPage(http.StatusOK, "Kích hoạt tài khoản thành công", fmt.Sprintf("Tài khoản %s đã sẵn sàng đăng nhập vào %s.", u.Email, u.ModuleLabel), backPath, "Mở trang API & Đăng nhập", true)
}

type moduleLoginRequest struct {
	ModuleToken string `json:"module_token"`
	Email       string `json:"email"`
	Password    string `json:"password"`
}

// PostModuleAuthLogin authenticates an activated user bound to the specified API Page.
func (h *Handler) PostModuleAuthLogin(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req moduleLoginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid login payload", cid)
		return
	}
	tok := strings.TrimSpace(req.ModuleToken)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	u, ok := h.store.GetModuleUserByModuleAndEmail(tok, email)
	if !ok {
		if h.auth != nil {
			if adminUser, _, adminOK := h.auth.Authenticate(r.Context(), email, req.Password); adminOK && adminUser != nil && strings.EqualFold(adminUser.Role, "ADMIN") {
				signed, err := h.auth.SignSession(adminUser, 24*time.Hour)
				if err != nil {
					WriteProblemJSON(w, http.StatusInternalServerError, "SESSION_ERROR", "Could not create session", cid)
					return
				}
				http.SetCookie(w, &http.Cookie{
					Name:     security.SessionCookieName,
					Value:    signed,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
					Secure:   isHTTPSRequest(r),
					MaxAge:   86400,
				})
				now := time.Now().UTC()
				displayName := strings.TrimSpace(adminUser.DisplayName)
				if displayName == "" {
					displayName = adminUser.Email
				}
				h.store.AppendAudit(domain.AuditEntry{
					ID:            "aud-" + generateID()[:12],
					TimestampUTC:  now,
					Actor:         adminUser.Email,
					Action:        "MODULE_ADMIN_LOGIN",
					ResourceType:  "module_page",
					ResourceID:    tok,
					CorrelationID: cid,
					Details:       fmt.Sprintf("Admin signed in to %s", h.resolveModuleLabel(tok)),
				})
				writeJSON(w, http.StatusOK, map[string]any{
					"authenticated":        true,
					"is_module_user":       false,
					"admin_session":        true,
					"email":                adminUser.Email,
					"full_name":            displayName + " (Admin)",
					"module_token":         tok,
					"must_change_password": false,
				})
				return
			}
		}
		WriteProblemJSON(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email hoặc mật khẩu không đúng cho API Page này", cid)
		return
	}
	if !security.VerifyPasswordPBKDF2(req.Password, u.PasswordHash) {
		WriteProblemJSON(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email hoặc mật khẩu không đúng cho API Page này", cid)
		return
	}
	switch u.Status {
	case "PENDING_ACTIVATION":
		WriteProblemJSON(w, http.StatusForbidden, "ACCOUNT_NOT_ACTIVATED", "Tài khoản chưa kích hoạt qua email (hiệu lực 24 giờ)", cid)
		return
	case "LOCKED":
		WriteProblemJSON(w, http.StatusLocked, "ACCOUNT_LOCKED", "Tài khoản đã bị quản trị viên khóa", cid)
		return
	case "EXPIRED":
		WriteProblemJSON(w, http.StatusGone, "ACTIVATION_EXPIRED", "Liên kết kích hoạt 24 giờ đã hết hạn. Vui lòng đăng ký lại", cid)
		return
	}
	now := time.Now().UTC()
	u.LastLoginAtUTC = &now
	u.LastActivityAtUTC = &now
	h.store.UpsertModuleUser(u)

	signed, err := h.auth.SignModuleSession(u.ID, u.Email, u.FullName, tok, 24*time.Hour)
	if err != nil {
		WriteProblemJSON(w, http.StatusInternalServerError, "SESSION_ERROR", "Could not create session", cid)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     security.ModuleSessionCookieName,
		Value:    signed,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
		MaxAge:   86400,
	})
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         u.Email,
		Action:        "MODULE_USER_LOGIN",
		ResourceType:  "module_user",
		ResourceID:    u.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("Signed in to %s", u.ModuleLabel),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":        true,
		"is_module_user":       true,
		"email":                u.Email,
		"full_name":            u.FullName,
		"module_token":         tok,
		"must_change_password": u.MustChangePassword,
	})
}

type moduleChangePasswordRequest struct {
	ModuleToken     string `json:"module_token"`
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// PostModuleAuthChangePassword lets an authenticated module user replace their initial password.
func (h *Handler) PostModuleAuthChangePassword(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req moduleChangePasswordRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid password change payload", cid)
		return
	}
	tok := strings.TrimSpace(req.ModuleToken)
	claims, ok := h.resolveActiveModuleSession(r, tok)
	if !ok {
		WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Vui lòng đăng nhập lại để đổi mật khẩu", cid)
		return
	}
	u, exists := h.store.GetModuleUserByID(claims.UserID)
	if !exists {
		u, exists = h.store.GetModuleUserByModuleAndEmail(claims.ModuleToken, claims.Email)
	}
	if !exists || u.Status != "ACTIVE" {
		WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Tài khoản không còn hiệu lực", cid)
		return
	}
	if !security.VerifyPasswordPBKDF2(req.CurrentPassword, u.PasswordHash) {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_CURRENT_PASSWORD", "Mật khẩu hiện tại không đúng", cid)
		return
	}
	if len(req.NewPassword) < 8 {
		WriteProblemJSON(w, http.StatusBadRequest, "WEAK_PASSWORD", "Mật khẩu mới phải có ít nhất 8 ký tự", cid)
		return
	}
	if req.NewPassword == req.CurrentPassword {
		WriteProblemJSON(w, http.StatusBadRequest, "SAME_PASSWORD", "Mật khẩu mới phải khác mật khẩu hiện tại", cid)
		return
	}
	newHash, err := security.HashPasswordPBKDF2(req.NewPassword)
	if err != nil {
		WriteProblemJSON(w, http.StatusInternalServerError, "HASH_ERROR", "Could not hash new password", cid)
		return
	}
	now := time.Now().UTC()
	u.PasswordHash = newHash
	u.MustChangePassword = false
	u.LastActivityAtUTC = &now
	h.store.UpsertModuleUser(u)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         u.Email,
		Action:        "MODULE_USER_PASSWORD_CHANGED",
		ResourceType:  "module_user",
		ResourceID:    u.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("Password updated for %s", u.ModuleLabel),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"changed":              true,
		"must_change_password": false,
		"message":              "Đổi mật khẩu thành công.",
	})
}

// PostModuleAuthLogout clears the per-API-Page session cookie.
func (h *Handler) PostModuleAuthLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     security.ModuleSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

// GetModuleAuthMe checks whether the caller holds an active session for the given module_token.
func (h *Handler) GetModuleAuthMe(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.URL.Query().Get("module_token"))
	adminClaims, adminOK := h.resolveAdminSession(r)
	if claims, ok := h.resolveActiveModuleSession(r, tok); ok {
		mustChange := false
		if u, exists := h.store.GetModuleUserByID(claims.UserID); exists {
			mustChange = u.MustChangePassword
		} else if u, exists := h.store.GetModuleUserByModuleAndEmail(claims.ModuleToken, claims.Email); exists {
			mustChange = u.MustChangePassword
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated":        true,
			"is_module_user":       true,
			"email":                claims.Email,
			"full_name":            claims.FullName,
			"module_token":         claims.ModuleToken,
			"admin_session":        adminOK,
			"must_change_password": mustChange,
		})
		return
	}
	if adminOK && adminClaims != nil {
		displayName := strings.TrimSpace(adminClaims.DisplayName)
		if displayName == "" {
			displayName = adminClaims.Email
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated":        true,
			"is_module_user":       false,
			"admin_session":        true,
			"email":                adminClaims.Email,
			"full_name":            displayName + " (Admin)",
			"module_token":         tok,
			"must_change_password": false,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":  false,
		"is_module_user": false,
		"module_token":   tok,
		"admin_session":  false,
	})
}

// ListModuleUsersAdmin returns paginated registered API Page users for the Audit Trail tab (5/page).
func (h *Handler) ListModuleUsersAdmin(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePageParams(r, 5)
	all := h.store.ListModuleUsers()
	now := time.Now().UTC()
	for i := range all {
		if all[i].Status == "PENDING_ACTIVATION" && now.After(all[i].ActivationExpiresAtUTC) {
			all[i].Status = "EXPIRED"
		}
	}
	total := len(all)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": all[start:end],
		"pagination": domain.PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			TotalCount: total,
			TotalPages: totalPages,
		},
	})
}

// PostModuleUserStatusAdmin locks, unlocks, activates, or resends 24h activation email for a module user.
func (h *Handler) PostModuleUserStatusAdmin(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	rest := strings.TrimPrefix(r.URL.Path, "/api/erp/v1/modules/users/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 || parts[1] != "status" || parts[0] == "" {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_PATH", "expected /api/erp/v1/modules/users/{id}/status", cid)
		return
	}
	userID := parts[0]
	u, ok := h.store.GetModuleUserByID(userID)
	if !ok {
		WriteProblemJSON(w, http.StatusNotFound, "USER_NOT_FOUND", "module user not found", cid)
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "invalid status payload", cid)
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	now := time.Now().UTC()
	previewURL := ""
	deliveryMode := ""
	switch action {
	case "lock":
		u.Status = "LOCKED"
	case "unlock", "activate":
		u.Status = "ACTIVE"
		if u.ActivatedAtUTC == nil {
			u.ActivatedAtUTC = &now
		}
		u.ActivationTokenHash = ""
	case "resend":
		rawAct, err := randomHexToken(32)
		if err != nil {
			WriteProblemJSON(w, http.StatusInternalServerError, "TOKEN_GEN_ERROR", "could not generate activation token", cid)
			return
		}
		u.Status = "PENDING_ACTIVATION"
		u.ActivationTokenHash = sha256Hex(rawAct)
		u.ActivationExpiresAtUTC = now.Add(24 * time.Hour)
		deliveryMode, previewURL = h.sendActivationEmail(r, u, rawAct, "")
	default:
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_ACTION", "action must be lock, unlock, activate, or resend", cid)
		return
	}
	h.store.UpsertModuleUser(u)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         "admin",
		Action:        "MODULE_USER_" + strings.ToUpper(action),
		ResourceType:  "module_user",
		ResourceID:    u.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("%s -> %s (%s)", u.Email, u.Status, u.ModuleLabel),
	})
	resp := map[string]any{"user": u}
	if deliveryMode != "" {
		resp["delivery_mode"] = deliveryMode
	}
	if previewURL != "" {
		resp["activation_preview_url"] = previewURL
	}
	writeJSON(w, http.StatusOK, resp)
}

// DeleteModuleUserAdmin permanently removes a registered API Page user account.
func (h *Handler) DeleteModuleUserAdmin(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/erp/v1/modules/users/"), "/")
	if id == "" || strings.Contains(id, "/") {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_PATH", "expected /api/erp/v1/modules/users/{id}", cid)
		return
	}
	u, ok := h.store.GetModuleUserByID(id)
	if !ok {
		WriteProblemJSON(w, http.StatusNotFound, "USER_NOT_FOUND", "module user not found", cid)
		return
	}
	h.store.DeleteModuleUser(id)
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  time.Now().UTC(),
		Actor:         "admin",
		Action:        "MODULE_USER_DELETED",
		ResourceType:  "module_user",
		ResourceID:    u.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("%s (%s)", u.Email, u.ModuleLabel),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": true,
		"id":      u.ID,
		"email":   u.Email,
	})
}
