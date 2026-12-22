package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
