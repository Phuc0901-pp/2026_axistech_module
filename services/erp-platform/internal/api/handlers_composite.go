package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

type createCompositeModuleRequest struct {
	Title          string   `json:"title"`
	DeviceTokens   []string `json:"device_tokens"`
	ForecastTokens []string `json:"forecast_tokens"`
}

// CreateCompositeModule bundles n encrypted device tokens + n forecast tokens into one `cmp_` module.
func (h *Handler) CreateCompositeModule(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	var req createCompositeModuleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_JSON", "Invalid composite module request body", cid)
		return
	}
	if len(req.DeviceTokens) == 0 && len(req.ForecastTokens) == 0 {
		WriteProblemJSON(w, http.StatusBadRequest, "EMPTY_COMPOSITE", "Select at least one device or forecast module", cid)
		return
	}

	devRefs := make([]security.CompositeDeviceRef, 0, len(req.DeviceTokens))
	seenDev := make(map[string]bool)
	for _, rawTok := range req.DeviceTokens {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		pid, did, err := h.tokens.DecodeDeviceToken(tok)
		if err != nil {
			WriteProblemJSON(w, http.StatusBadRequest, "INVALID_DEVICE_TOKEN", err.Error(), cid)
			return
		}
		key := pid + "|" + did
		if seenDev[key] {
			continue
		}
		seenDev[key] = true
		devRefs = append(devRefs, security.CompositeDeviceRef{ProjectID: pid, DeviceID: did})
	}

	fcRefs := make([]security.CompositeForecastRef, 0, len(req.ForecastTokens))
	seenFc := make(map[string]bool)
	for _, rawTok := range req.ForecastTokens {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		pid, lat, lon, err := h.tokens.DecodeForecastToken(tok)
		if err != nil {
			WriteProblemJSON(w, http.StatusBadRequest, "INVALID_FORECAST_TOKEN", err.Error(), cid)
			return
		}
		key := fmt.Sprintf("%s|%.5f|%.5f", pid, lat, lon)
		if seenFc[key] {
			continue
		}
		seenFc[key] = true
		fcRefs = append(fcRefs, security.CompositeForecastRef{ProjectID: pid, Latitude: lat, Longitude: lon})
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("Tổng hợp (%d thiết bị · %d dự báo)", len(devRefs), len(fcRefs))
	}

	tok, err := h.tokens.EncodeCompositeToken(security.CompositeTokenClaims{
		Title:     title,
		Devices:   devRefs,
		Forecasts: fcRefs,
	})
	if err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "COMPOSITE_ENCODE_ERROR", err.Error(), cid)
		return
	}

	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  time.Now().UTC(),
		Actor:         "api-module-builder",
		Action:        "COMPOSITE_MODULE_CREATED",
		ResourceType:  "composite_module",
		ResourceID:    tokenShortLabel(tok, "cmp"),
		CorrelationID: cid,
		Details:       fmt.Sprintf("%s (%d devices, %d forecasts)", title, len(devRefs), len(fcRefs)),
	})

	saved := domain.SavedCompositeModule{
		ID:             "cmp-save-" + generateID()[:10],
		Title:          title,
		Token:          tok,
		DeviceTokens:   req.DeviceTokens,
		ForecastTokens: req.ForecastTokens,
		DeviceCount:    len(devRefs),
		ForecastCount:  len(fcRefs),
		APIURL:         "/api/tbsgagtech/v1/modules/composite/" + tok,
		UIURL:          "/tbsgagtech/v1/modules/composite/" + tok,
		EmbedURL:       "/tbsgagtech/v1/modules/composite/" + tok + "?embed=1",
		CreatedBy:      "admin",
		CreatedAtUTC:   time.Now().UTC(),
		UpdatedAtUTC:   time.Now().UTC(),
	}
	h.store.UpsertSavedComposite(saved)

	uiURL := saved.UIURL
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":             saved.ID,
		"namespace":      "tbsgagtech",
		"token":          tok,
		"title":          title,
		"api_url":        saved.APIURL,
		"ui_url":         uiURL,
		"embed_url":      saved.EmbedURL,
		"device_count":   len(devRefs),
		"forecast_count": len(fcRefs),
	})
}

// GetCompositeModule resolves a `cmp_` token into its aggregated devices & forecast items.
func (h *Handler) GetCompositeModule(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	if rotated, _, ev := h.tokens.CheckAndAutoRotate(time.Now().UTC()); rotated && ev != nil {
		h.store.AppendAudit(domain.AuditEntry{
			ID:            "aud-" + generateID()[:12],
			TimestampUTC:  ev.RotatedAtUTC,
			Actor:         ev.Actor,
			Action:        "TOKEN_ROTATED_AUTO_TTL",
			ResourceType:  "token_policy",
			ResourceID:    fmt.Sprintf("gen-%d", ev.Generation),
			CorrelationID: cid,
			Details:       ev.Reason,
		})
	}
	activeGen := h.tokens.GetPolicy().Generation
	token := strings.TrimPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/composite/")
	token = strings.Trim(token, "/")
	claims, err := h.tokens.DecodeCompositeToken(token)
	if err != nil {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, tokenShortLabel(token, "invalid-composite-token"), activeGen, http.StatusBadRequest)
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_COMPOSITE_TOKEN", err.Error(), cid)
		return
	}

	type compositeDeviceItem struct {
		Token            string                    `json:"token"`
		ProjectID        string                    `json:"project_id"`
		APIURL           string                    `json:"api_url"`
		UIURL            string                    `json:"ui_url"`
		EmbedURL         string                    `json:"embed_url"`
		Device           domain.Device             `json:"device"`
		PowerState       map[string]string         `json:"power_state"`
		AvailableMetrics []string                  `json:"available_metrics"`
		LatestReadings   []domain.TelemetryReading `json:"latest_readings,omitempty"`
	}
	type compositeForecastItem struct {
		Token     string               `json:"token"`
		ProjectID string               `json:"project_id"`
		Name      string               `json:"name"`
		Latitude  float64              `json:"latitude"`
		Longitude float64              `json:"longitude"`
		APIURL    string               `json:"api_url"`
		UIURL     string               `json:"ui_url"`
		EmbedURL  string               `json:"embed_url"`
		Current   *domain.ForecastStep `json:"current,omitempty"`
	}

	devItems := make([]compositeDeviceItem, 0, len(claims.Devices))
	for _, ref := range claims.Devices {
		var dev *domain.Device
		for _, d := range h.store.GetDevices(ref.ProjectID) {
			if d.ID == ref.DeviceID {
				dc := d
				dev = &dc
				break
			}
		}
		if dev == nil {
			continue
		}
		var snap *domain.DeviceSnapshot
		for _, s := range h.store.GetSnapshots(ref.ProjectID) {
			if s.DeviceID == ref.DeviceID {
				sc := s
				snap = &sc
				break
			}
		}
		powerLabel := "OFF"
		powerReason := "No Signal"
		if !dev.Active {
			powerReason = "Disabled"
		} else if snap != nil && snap.Status == "LIVE" && snap.LatestTimestampUTC != nil {
			age := time.Since(snap.LatestTimestampUTC.UTC())
			if age <= 6*time.Hour {
				powerLabel = "ON"
				powerReason = "Active"
			} else {
				powerReason = fmt.Sprintf("Offline %dh ago", int(age.Hours()))
			}
		}
		metricSet := make(map[string]struct{})
		var latestReadings []domain.TelemetryReading
		if snap != nil {
			latestReadings = snap.Readings
			for _, rd := range snap.Readings {
				if rd.Metric != "" {
					metricSet[rd.Metric] = struct{}{}
				}
			}
		}
		availableMetrics := make([]string, 0, len(metricSet))
		for m := range metricSet {
			availableMetrics = append(availableMetrics, m)
		}
		sort.Strings(availableMetrics)
		devTok, err := h.tokens.EncodeDeviceToken(ref.ProjectID, ref.DeviceID)
		if err != nil {
			continue
		}
		uiURL := "/tbsgagtech/v1/modules/devices/" + devTok
		devItems = append(devItems, compositeDeviceItem{
			Token:            devTok,
			ProjectID:        ref.ProjectID,
			APIURL:           "/api/tbsgagtech/v1/modules/devices/" + devTok,
			UIURL:            uiURL,
			EmbedURL:         uiURL + "?embed=1",
			Device:           *dev,
			PowerState:       map[string]string{"status": powerLabel, "reason": powerReason},
			AvailableMetrics: availableMetrics,
			LatestReadings:   latestReadings,
		})
	}

	fcItems := make([]compositeForecastItem, 0, len(claims.Forecasts))
	for _, ref := range claims.Forecasts {
		bundle := h.store.GetForecast(ref.ProjectID)
		locName := ref.ProjectID + " Forecast"
		var curStep *domain.ForecastStep
		if bundle != nil {
			if bundle.MetNorway.Location != nil && strings.TrimSpace(bundle.MetNorway.Location.Name) != "" {
				locName = bundle.MetNorway.Location.Name
			}
			steps := bundle.MetNorway.Steps
			if len(steps) > 0 {
				idx := bundle.MetNorway.CurrentStepIndex
				if idx < 0 || idx >= len(steps) {
					idx = 0
				}
				cs := steps[idx]
				curStep = &cs
			}
		}
		fcTok, err := h.tokens.EncodeForecastToken(ref.ProjectID, ref.Latitude, ref.Longitude)
		if err != nil {
			continue
		}
		uiURL := "/tbsgagtech/v1/modules/forecast/" + fcTok
		fcItems = append(fcItems, compositeForecastItem{
			Token:     fcTok,
			ProjectID: ref.ProjectID,
			Name:      locName,
			Latitude:  ref.Latitude,
			Longitude: ref.Longitude,
			APIURL:    "/api/tbsgagtech/v1/modules/forecast/" + fcTok,
			UIURL:     uiURL,
			EmbedURL:  uiURL + "?embed=1",
			Current:   curStep,
		})
	}

	title := strings.TrimSpace(claims.Title)
	if title == "" {
		title = fmt.Sprintf("Tổng hợp (%d thiết bị · %d dự báo)", len(devItems), len(fcItems))
	}

	allFields := make([]domain.FieldLocation, 0)
	seenProj := make(map[string]bool)
	seenField := make(map[string]bool)
	for _, ref := range claims.Devices {
		if seenProj[ref.ProjectID] {
			continue
		}
		seenProj[ref.ProjectID] = true
		for _, fld := range h.store.GetFields(ref.ProjectID) {
			if fld.ID != "" && seenField[fld.ID] {
				continue
			}
			if fld.ID != "" {
				seenField[fld.ID] = true
			}
			allFields = append(allFields, fld)
		}
	}
	for _, ref := range claims.Forecasts {
		if seenProj[ref.ProjectID] {
			continue
		}
		seenProj[ref.ProjectID] = true
		for _, fld := range h.store.GetFields(ref.ProjectID) {
			if fld.ID != "" && seenField[fld.ID] {
				continue
			}
			if fld.ID != "" {
				seenField[fld.ID] = true
			}
			allFields = append(allFields, fld)
		}
	}

	if !(r.URL.Query().Get("admin_preview") == "1" && h.hasAdminOrKeyAuth(r)) {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, title, activeGen, http.StatusOK)
	}

	savedPairs := []domain.CompositeComparePair{}
	if saved, ok := h.store.GetSavedCompositeByToken(token); ok && len(saved.ComparePairs) > 0 {
		savedPairs = saved.ComparePairs
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"namespace":      "tbsgagtech",
		"token":          token,
		"title":          title,
		"ui_url":         "/tbsgagtech/v1/modules/composite/" + token,
		"embed_url":      "/tbsgagtech/v1/modules/composite/" + token + "?embed=1",
		"device_count":   len(devItems),
		"forecast_count": len(fcItems),
		"compare_pairs":  savedPairs,
		"fields":         allFields,
		"devices":        devItems,
		"forecasts":      fcItems,
	})
}
