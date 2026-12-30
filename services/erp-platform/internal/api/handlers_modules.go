package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

func parsePageParams(r *http.Request, defaultSize int) (int, int) {
	page := 1
	pageSize := defaultSize
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			page = v
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("page_size")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			if v > 100 {
				v = 100
			}
			pageSize = v
		}
	}
	return page, pageSize
}

func resolveForecastPoint(bundle *domain.ProjectForecastBundle, devices []domain.Device) (string, *float64, *float64, *float64, string) {
	if bundle != nil && bundle.MetNorway.Location != nil && bundle.MetNorway.Location.Latitude != nil && bundle.MetNorway.Location.Longitude != nil {
		return bundle.MetNorway.Location.Name, bundle.MetNorway.Location.Latitude, bundle.MetNorway.Location.Longitude, bundle.MetNorway.Location.Elevation, bundle.MetNorway.Location.TimeZone
	}
	for _, d := range devices {
		if d.Coordinates != nil {
			lat, lon := d.Coordinates.Latitude, d.Coordinates.Longitude
			return d.Name, &lat, &lon, nil, "UTC"
		}
	}
	return "", nil, nil, nil, "UTC"
}

func tokenShortLabel(token, fallback string) string {
	t := strings.TrimSpace(token)
	if len(t) > 16 {
		return t[:16] + "..."
	}
	if t != "" {
		return t
	}
	return fallback
}

func (h *Handler) GetModulesCatalog(w http.ResponseWriter, r *http.Request) {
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
	type deviceCatalogItem struct {
		Token       string              `json:"token"`
		ProjectID   string              `json:"project_id"`
		ProjectName string              `json:"project_name"`
		DeviceID    string              `json:"device_id"`
		Name        string              `json:"name"`
		SourceCode  string              `json:"source_code"`
		Active      bool                `json:"active"`
		Coordinates *domain.Coordinates `json:"coordinates,omitempty"`
		UIURL       string              `json:"ui_url"`
		EmbedURL    string              `json:"embed_url"`
		APIURL      string              `json:"api_url"`
	}
	type forecastCatalogItem struct {
		Token       string   `json:"token"`
		ProjectID   string   `json:"project_id"`
		ProjectName string   `json:"project_name"`
		Name        string   `json:"name"`
		Latitude    *float64 `json:"latitude,omitempty"`
		Longitude   *float64 `json:"longitude,omitempty"`
		UIURL       string   `json:"ui_url"`
		EmbedURL    string   `json:"embed_url"`
		APIURL      string   `json:"api_url"`
	}

	devItems := make([]deviceCatalogItem, 0)
	fcItems := make([]forecastCatalogItem, 0)

	for _, p := range h.store.GetProjects() {
		devs := h.store.GetDevices(p.ID)
		for _, d := range devs {
			tok, err := h.tokens.EncodeDeviceToken(p.ID, d.ID)
			if err != nil {
				continue
			}
			uiURL := "/tbsgagtech/v1/modules/devices/" + tok
			devItems = append(devItems, deviceCatalogItem{
				Token:       tok,
				ProjectID:   p.ID,
				ProjectName: p.Name,
				DeviceID:    d.ID,
				Name:        d.Name,
				SourceCode:  d.SourceCode,
				Active:      d.Active,
				Coordinates: d.Coordinates,
				UIURL:       uiURL,
				EmbedURL:    uiURL + "?embed=1",
				APIURL:      "/api/tbsgagtech/v1/modules/devices/" + tok,
			})
		}

		bundle := h.store.GetForecast(p.ID)
		name, lat, lon, _, _ := resolveForecastPoint(bundle, devs)
		if lat != nil && lon != nil {
			tok, err := h.tokens.EncodeForecastToken(p.ID, *lat, *lon)
			if err == nil {
				if name == "" {
					name = p.Name + " Forecast"
				}
				uiURL := "/tbsgagtech/v1/modules/forecast/" + tok
				fcItems = append(fcItems, forecastCatalogItem{
					Token:       tok,
					ProjectID:   p.ID,
					ProjectName: p.Name,
					Name:        name,
					Latitude:    lat,
					Longitude:   lon,
					UIURL:       uiURL,
					EmbedURL:    uiURL + "?embed=1",
					APIURL:      "/api/tbsgagtech/v1/modules/forecast/" + tok,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"namespace": "tbsgagtech",
		"standard":  "ISO-42010/ISO-27001/RFC-4648",
		"devices":   devItems,
		"forecasts": fcItems,
	})
}

func (h *Handler) GetDeviceModule(w http.ResponseWriter, r *http.Request) {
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
	token := strings.TrimPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/devices/")
	token = strings.Trim(token, "/")
	projectID, deviceID, err := h.tokens.DecodeDeviceToken(token)
	if err != nil {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, tokenShortLabel(token, "invalid-device-token"), activeGen, http.StatusBadRequest)
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_RESOURCE_TOKEN", err.Error(), cid)
		return
	}

	var dev *domain.Device
	for _, d := range h.store.GetDevices(projectID) {
		if d.ID == deviceID {
			copyDev := d
			dev = &copyDev
			break
		}
	}
	if dev == nil {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, deviceID, activeGen, http.StatusNotFound)
		WriteProblemJSON(w, http.StatusNotFound, "DEVICE_NOT_FOUND", "device not found for resource token", cid)
		return
	}

	var snap *domain.DeviceSnapshot
	for _, s := range h.store.GetSnapshots(projectID) {
		if s.DeviceID == deviceID {
			copySnap := s
			snap = &copySnap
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

	requestedMetric := strings.TrimSpace(r.URL.Query().Get("metric"))
	hours := parseHoursParam(r, 24, 720)
	history := h.svc.GetTelemetryHistory(r.Context(), projectID, deviceID, hours, cid)
	if len(history) == 0 && snap != nil {
		history = snap.Readings
	}
	if strings.EqualFold(dev.SourceCode, "weather") && len(history) > 0 {
		if hourly := deriveHourlyRainfallReadings(history); len(hourly) > 0 {
			history = append(append([]domain.TelemetryReading{}, history...), hourly...)
		}
	}

	metricSet := make(map[string]struct{})
	for _, rd := range history {
		if rd.Metric != "" {
			metricSet[rd.Metric] = struct{}{}
		}
	}
	if _, hasHourly := metricSet["rainfall_1h"]; hasHourly {
		delete(metricSet, "rainfall_last_24hrs")
		delete(metricSet, "rainfall_24h")
		delete(metricSet, "rainfall_total")
		delete(metricSet, "rainfall")
	}
	availableMetrics := make([]string, 0, len(metricSet))
	for m := range metricSet {
		availableMetrics = append(availableMetrics, m)
	}
	metricDisplayRank := func(raw string) int {
		k := strings.ToLower(strings.TrimSpace(raw))
		switch k {
		case "temperature", "air_temperature":
			return 0
		case "humidity", "relative_humidity":
			return 1
		case "rainfall_1h":
			return 2
		case "rainfall_last_24hrs", "rainfall_24h":
			return 3
		case "rainfall_total", "rainfall", "precipitation_1h":
			return 4
		case "wind_direction":
			return 5
		case "wind_gust":
			return 6
		case "wind_speed":
			return 7
		case "atmos_pressure", "pressure":
			return 8
		case "msl_pressure":
			return 9
		case "dew_point":
			return 10
		case "solar_radiation":
			return 11
		case "uv_index":
			return 12
		case "delta_t":
			return 13
		case "signal_strength_dbm", "rssi":
			return 14
		case "battery_pct", "battery_level", "battery":
			return 15
		default:
			return 999
		}
	}
	sort.Slice(availableMetrics, func(i, j int) bool {
		ri, rj := metricDisplayRank(availableMetrics[i]), metricDisplayRank(availableMetrics[j])
		if ri != rj {
			return ri < rj
		}
		return availableMetrics[i] < availableMetrics[j]
	})

	filtered := make([]domain.TelemetryReading, 0, len(history))
	selectedMetric := requestedMetric
	if selectedMetric == "" && len(availableMetrics) > 0 {
		selectedMetric = availableMetrics[0]
	}
	unit := ""
	for _, rd := range history {
		if selectedMetric == "" && rd.Metric != "" {
			selectedMetric = rd.Metric
		}
		if selectedMetric == "" || rd.Metric == selectedMetric {
			if unit == "" {
				unit = rd.Unit
			}
			filtered = append(filtered, rd)
		}
	}

	page, pageSize := parsePageParams(r, 10)
	// Deduplicate table rows per minute bucket (newest-first) before pagination so laptop always shows full 5 rows/page.
	sortedTable := make([]domain.TelemetryReading, len(filtered))
	copy(sortedTable, filtered)
	sort.Slice(sortedTable, func(i, j int) bool {
		return sortedTable[i].TimestampUTC.After(sortedTable[j].TimestampUTC)
	})
	tableRows := make([]domain.TelemetryReading, 0, len(sortedTable))
	seenMinute := make(map[string]struct{}, len(sortedTable))
	for _, rd := range sortedTable {
		depthVal := 0
		if rd.DepthLevel != nil {
			depthVal = *rd.DepthLevel
		}
		key := fmt.Sprintf("%s|%d|%s", rd.Metric, depthVal, rd.TimestampUTC.UTC().Truncate(time.Minute).Format(time.RFC3339))
		if _, dup := seenMinute[key]; dup {
			continue
		}
		seenMinute[key] = struct{}{}
		tableRows = append(tableRows, rd)
	}
	sortBy := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort_by")))
	sortDir := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort_dir")))
	asc := sortDir == "asc"
	if sortBy != "" || sortDir != "" {
		sort.Slice(tableRows, func(i, j int) bool {
			a, b := tableRows[i], tableRows[j]
			switch sortBy {
			case "value":
				va, vb := 0.0, 0.0
				if a.Value != nil {
					va = *a.Value
				}
				if b.Value != nil {
					vb = *b.Value
				}
				if va != vb {
					if asc {
						return va < vb
					}
					return va > vb
				}
			case "depth":
				da, db := 0, 0
				if a.DepthLevel != nil {
					da = *a.DepthLevel
				}
				if b.DepthLevel != nil {
					db = *b.DepthLevel
				}
				if da != db {
					if asc {
						return da < db
					}
					return da > db
				}
			case "metric":
				if a.Metric != b.Metric {
					if asc {
						return a.Metric < b.Metric
					}
					return a.Metric > b.Metric
				}
			}
			if asc {
				return a.TimestampUTC.Before(b.TimestampUTC)
			}
			return a.TimestampUTC.After(b.TimestampUTC)
		})
	}
	total := len(tableRows)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	type seriesPoint struct {
		TimeUTC string  `json:"t"`
		Value   float64 `json:"v"`
	}
	pts := make([]seriesPoint, 0, len(filtered))
	for _, rd := range filtered {
		if rd.Value != nil {
			pts = append(pts, seriesPoint{TimeUTC: rd.TimestampUTC.UTC().Format(time.RFC3339), Value: *rd.Value})
		}
	}

	chartPayload := map[string]any{"metric": selectedMetric, "unit": unit, "points": pts}
	if selectedMetric == "rainfall_1h" || selectedMetric == "rainfall" {
		chartPayload["chart_type"] = "bar"
	}
	if selectedMetric == "wind_direction" {
		speedPts := make([]seriesPoint, 0)
		for _, rd := range history {
			if rd.Metric == "wind_speed" && rd.Value != nil {
				speedPts = append(speedPts, seriesPoint{TimeUTC: rd.TimestampUTC.UTC().Format(time.RFC3339), Value: *rd.Value})
			}
		}
		if len(speedPts) > 0 {
			chartPayload["companion_speed_points"] = speedPts
		}
	}

	var devMeta *domain.DeviceMetadata
	if snap != nil {
		mCopy := snap.Metadata
		devMeta = &mCopy
	}

	if !(r.URL.Query().Get("admin_preview") == "1" && h.hasAdminOrKeyAuth(r)) {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, dev.Name, activeGen, http.StatusOK)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"namespace":         "tbsgagtech",
		"token":             token,
		"ui_url":            "/tbsgagtech/v1/modules/devices/" + token,
		"embed_url":         "/tbsgagtech/v1/modules/devices/" + token + "?embed=1",
		"device":            dev,
		"metadata":          devMeta,
		"power_state":       map[string]string{"status": powerLabel, "reason": powerReason},
		"available_metrics": availableMetrics,
		"geolocation":       map[string]any{"coordinates": dev.Coordinates, "fields": h.store.GetFields(projectID)},
		"table":             map[string]any{"page": page, "page_size": pageSize, "total": total, "rows": tableRows[start:end]},
		"chart":             chartPayload,
	})
}

func (h *Handler) GetForecastModule(w http.ResponseWriter, r *http.Request) {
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
	token := strings.TrimPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/forecast/")
	token = strings.Trim(token, "/")
	projectID, lat, lon, err := h.tokens.DecodeForecastToken(token)
	if err != nil {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, tokenShortLabel(token, "invalid-forecast-token"), activeGen, http.StatusBadRequest)
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_RESOURCE_TOKEN", err.Error(), cid)
		return
	}

	bundle := h.store.GetForecast(projectID)
	if bundle == nil {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, projectID, activeGen, http.StatusNotFound)
		WriteProblemJSON(w, http.StatusNotFound, "FORECAST_NOT_FOUND", "forecast not cached for project", cid)
		return
	}

	metric := strings.TrimSpace(r.URL.Query().Get("metric"))
	if metric == "" {
		metric = "temperature"
	}
	unit := "°C"
	chartType := "line"
	pickVal := func(st domain.ForecastStep) *float64 {
		switch metric {
		case "feels_like":
			unit = "°C"
			return st.FeelsLike
		case "dew_point":
			unit = "°C"
			return st.DewPoint
		case "precipitation_1h":
			unit = "mm"
			chartType = "bar"
			if st.Precipitation1h != nil {
				return st.Precipitation1h
			}
			if st.IntervalHours >= 6 {
				return st.Precipitation6h
			}
			return nil
		case "humidity":
			unit = "%"
			return st.Humidity
		case "wind_speed":
			unit = "km/h"
			return st.WindSpeed
		case "pressure":
			unit = "hPa"
			return st.Pressure
		case "cloud_cover":
			unit = "%"
			return st.CloudCover
		case "uv_index":
			unit = "UV"
			return st.UVIndex
		default:
			metric = "temperature"
			unit = "°C"
			return st.Temperature
		}
	}

	steps := bundle.MetNorway.Steps
	type forecastRow struct {
		TimeUTC       string   `json:"time_utc"`
		TimeLoc       string   `json:"time_local"`
		IntervalHours int      `json:"interval_hours,omitempty"`
		Symbol        string   `json:"symbol"`
		Value         *float64 `json:"value"`
		Unit          string   `json:"unit"`
		Rain1h        *float64 `json:"precipitation_1h,omitempty"`
		Rain6h        *float64 `json:"precipitation_6h,omitempty"`
		WindKmh       *float64 `json:"wind_speed,omitempty"`
	}
	type seriesPoint struct {
		TimeUTC       string   `json:"t"`
		Value         float64  `json:"v"`
		IntervalHours int      `json:"ih,omitempty"`
		Symbol        string   `json:"sym,omitempty"`
		Rain1h        *float64 `json:"r1,omitempty"`
		Rain6h        *float64 `json:"r6,omitempty"`
		WindKmh       *float64 `json:"ws,omitempty"`
	}
	allRows := make([]forecastRow, 0, len(steps))
	pts := make([]seriesPoint, 0, len(steps))
	for _, st := range steps {
		v := pickVal(st)
		allRows = append(allRows, forecastRow{
			TimeUTC:       st.TimeUTC.UTC().Format(time.RFC3339),
			TimeLoc:       st.TimeLocal,
			IntervalHours: st.IntervalHours,
			Symbol:        st.Symbol,
			Value:         v,
			Unit:          unit,
			Rain1h:        st.Precipitation1h,
			Rain6h:        st.Precipitation6h,
			WindKmh:       st.WindSpeed,
		})
		if v != nil {
			pts = append(pts, seriesPoint{
				TimeUTC:       st.TimeUTC.UTC().Format(time.RFC3339),
				Value:         *v,
				IntervalHours: st.IntervalHours,
				Symbol:        st.Symbol,
				Rain1h:        st.Precipitation1h,
				Rain6h:        st.Precipitation6h,
				WindKmh:       st.WindSpeed,
			})
		}
	}

	fcSortBy := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort_by")))
	fcSortDir := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort_dir")))
	if fcSortBy != "" || fcSortDir != "" {
		fcAsc := fcSortDir == "asc"
		fPtr := func(p *float64) (float64, bool) {
			if p == nil {
				return 0, false
			}
			return *p, true
		}
		cmpOptFloat := func(pa, pb *float64) (int, bool) {
			va, oka := fPtr(pa)
			vb, okb := fPtr(pb)
			if !oka && !okb {
				return 0, false
			}
			if !oka {
				return 1, true
			}
			if !okb {
				return -1, true
			}
			if va == vb {
				return 0, false
			}
			if fcAsc {
				if va < vb {
					return -1, true
				}
				return 1, true
			}
			if va > vb {
				return -1, true
			}
			return 1, true
		}
		rainVal := func(row forecastRow) *float64 {
			if row.Rain1h != nil {
				return row.Rain1h
			}
			if row.IntervalHours >= 6 {
				return row.Rain6h
			}
			return nil
		}
		sort.Slice(allRows, func(i, j int) bool {
			a, b := allRows[i], allRows[j]
			switch fcSortBy {
			case "value":
				if c, ok := cmpOptFloat(a.Value, b.Value); ok {
					return c < 0
				}
			case "rain":
				if c, ok := cmpOptFloat(rainVal(a), rainVal(b)); ok {
					return c < 0
				}
			case "wind":
				if c, ok := cmpOptFloat(a.WindKmh, b.WindKmh); ok {
					return c < 0
				}
			case "weather":
				if a.Symbol != b.Symbol {
					if fcAsc {
						return a.Symbol < b.Symbol
					}
					return a.Symbol > b.Symbol
				}
			}
			if fcAsc {
				return a.TimeUTC < b.TimeUTC
			}
			return a.TimeUTC > b.TimeUTC
		})
	}

	page, pageSize := parsePageParams(r, 10)
	total := len(allRows)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	locName := "Forecast Target Point"
	tz := "UTC"
	var elev *float64
	if bundle.MetNorway.Location != nil {
		if bundle.MetNorway.Location.Name != "" {
			locName = bundle.MetNorway.Location.Name
		}
		if bundle.MetNorway.Location.TimeZone != "" {
			tz = bundle.MetNorway.Location.TimeZone
		}
		elev = bundle.MetNorway.Location.Elevation
	}

	var currentStep *domain.ForecastStep
	if len(steps) > 0 {
		idx := bundle.MetNorway.CurrentStepIndex
		if idx < 0 || idx >= len(steps) {
			idx = 0
		}
		cCopy := steps[idx]
		currentStep = &cCopy
	}

	if !(r.URL.Query().Get("admin_preview") == "1" && h.hasAdminOrKeyAuth(r)) {
		h.access.RecordAccess(r.Context(), r, "API_DATA", r.URL.Path, locName, activeGen, http.StatusOK)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"namespace":      "tbsgagtech",
		"token":          token,
		"ui_url":         "/tbsgagtech/v1/modules/forecast/" + token,
		"embed_url":      "/tbsgagtech/v1/modules/forecast/" + token + "?embed=1",
		"current":        currentStep,
		"dashboard_meta": buildForecastDashboardMeta(steps, bundle.MetNorway.CurrentStepIndex),
		"location": map[string]any{
			"name":      locName,
			"latitude":  lat,
			"longitude": lon,
			"elevation": elev,
			"time_zone": tz,
		},
		"table": map[string]any{"page": page, "page_size": pageSize, "total": total, "rows": allRows[start:end]},
		"chart": map[string]any{"metric": metric, "unit": unit, "chart_type": chartType, "points": pts},
	})
}

