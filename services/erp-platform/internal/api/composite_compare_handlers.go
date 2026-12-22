package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
)

type csvMetricSpec struct {
	metric string
	unit   string
}

var weatherCSVHeaderMap = map[string]csvMetricSpec{
	"rainfall (mm)":                {metric: "rainfall", unit: "mm"},
	"total rainfall (mm)":          {metric: "rainfall_total", unit: "mm"},
	"average wind speed (km/h)":    {metric: "wind_speed", unit: "km/h"},
	"min wind speed (km/h)":        {metric: "wind_speed_min", unit: "km/h"},
	"wind gust (km/h)":             {metric: "wind_gust", unit: "km/h"},
	"msl pressure (hpa)":           {metric: "msl_pressure", unit: "hPa"},
	"average humidity (%)":         {metric: "humidity", unit: "%"},
	"atmospheric pressure (hpa)":   {metric: "atmos_pressure", unit: "hPa"},
	"averagesolarradiation (w/m2)": {metric: "solar_radiation", unit: "W/m²"},
	"signal strength":              {metric: "signal_strength_dbm", unit: "dBm"},
	"battery level (%)":            {metric: "battery_pct", unit: "%"},
	"uv index":                     {metric: "uv_index", unit: "UV"},
	"atmospheric temperature (°c)": {metric: "temperature", unit: "°C"},
	"average delta t (°c)":         {metric: "delta_t", unit: "°C"},
	"average dew point (°c)":       {metric: "dew_point", unit: "°C"},
	"average wind direction (°)":   {metric: "wind_direction", unit: "deg"},
}

func normalizeCSVHeader(h string) string {
	h = strings.TrimPrefix(h, "\xEF\xBB\xBF")
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(h)), " "))
}

func parseFlexibleCSVTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"02/01/2006 15:04:05",
		"02/01/2006 15:04",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			if layout == "2006-01-02 15:04:05" || layout == "2006-01-02 15:04" || layout == "02/01/2006 15:04:05" || layout == "02/01/2006 15:04" {
				t = t.Add(-7 * time.Hour)
			}
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// PostImportTelemetryCSV ingests historical AxisStream Weather Station CSV rows into the ERP store.
func (h *Handler) PostImportTelemetryCSV(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)

	var rawBytes []byte
	var err error
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(20 << 20); err != nil {
			WriteProblemJSON(w, http.StatusBadRequest, "INVALID_MULTIPART", "Could not parse uploaded CSV form", cid)
			return
		}
		f, _, ferr := r.FormFile("file")
		if ferr != nil {
			WriteProblemJSON(w, http.StatusBadRequest, "MISSING_FILE", "Expected multipart field 'file'", cid)
			return
		}
		defer f.Close()
		rawBytes, err = io.ReadAll(f)
	} else {
		rawBytes, err = io.ReadAll(r.Body)
	}
	if err != nil || len(bytes.TrimSpace(rawBytes)) == 0 {
		WriteProblemJSON(w, http.StatusBadRequest, "EMPTY_CSV", "CSV payload is empty or unreadable", cid)
		return
	}
	rawBytes = bytes.TrimPrefix(rawBytes, []byte("\xEF\xBB\xBF"))

	reader := csv.NewReader(bytes.NewReader(rawBytes))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil || len(records) < 2 {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_CSV", "CSV must contain a header row and at least one data row", cid)
		return
	}

	header := records[0]
	tsIdx := -1
	devIDIdx := -1
	metricCols := make(map[int]csvMetricSpec)
	for i, col := range header {
		norm := normalizeCSVHeader(col)
		switch norm {
		case "timestamp", "time", "timestamp_utc":
			tsIdx = i
		case "device id", "device_id", "external_id":
			devIDIdx = i
		default:
			if spec, ok := weatherCSVHeaderMap[norm]; ok {
				metricCols[i] = spec
			}
		}
	}
	if tsIdx < 0 || len(metricCols) == 0 {
		WriteProblemJSON(w, http.StatusBadRequest, "UNRECOGNIZED_CSV_SCHEMA", "CSV missing Timestamp or recognized weather metric columns", cid)
		return
	}

	// Detect external Device ID from first non-empty row
	csvExtID := ""
	if devIDIdx >= 0 {
		for _, row := range records[1:] {
			if devIDIdx < len(row) && strings.TrimSpace(row[devIDIdx]) != "" {
				csvExtID = strings.TrimSpace(row[devIDIdx])
				break
			}
		}
	}

	// Resolve target (projectID, device)
	preferredProj := strings.TrimSpace(r.URL.Query().Get("project_id"))
	targetProj := ""
	var targetDev *domain.Device
	projects := h.store.GetProjects()
	for _, p := range projects {
		if preferredProj != "" && p.ID != preferredProj {
			continue
		}
		for _, d := range h.store.GetDevices(p.ID) {
			if csvExtID != "" && (strings.EqualFold(d.ExternalID, csvExtID) || strings.EqualFold(d.ID, csvExtID)) {
				dc := d
				targetProj = p.ID
				targetDev = &dc
				break
			}
		}
		if targetDev != nil {
			break
		}
	}
	if targetDev == nil && preferredProj == "" {
		// Retry across all projects if preferredProj didn't match
		for _, p := range projects {
			for _, d := range h.store.GetDevices(p.ID) {
				if csvExtID != "" && (strings.EqualFold(d.ExternalID, csvExtID) || strings.EqualFold(d.ID, csvExtID)) {
					dc := d
					targetProj = p.ID
					targetDev = &dc
					break
				}
			}
			if targetDev != nil {
				break
			}
		}
	}
	if targetDev == nil {
		// Fallback to first weather device (or first device) in preferred/default project
		for _, p := range projects {
			if preferredProj != "" && p.ID != preferredProj {
				continue
			}
			devs := h.store.GetDevices(p.ID)
			for _, d := range devs {
				if strings.EqualFold(d.SourceCode, "weather") {
					dc := d
					targetProj = p.ID
					targetDev = &dc
					break
				}
			}
			if targetDev == nil && len(devs) > 0 {
				dc := devs[0]
				targetProj = p.ID
				targetDev = &dc
			}
			if targetDev != nil {
				break
			}
		}
	}
	if targetProj == "" || targetDev == nil {
		WriteProblemJSON(w, http.StatusNotFound, "DEVICE_NOT_FOUND", "No matching device found to attach CSV telemetry", cid)
		return
	}

	parsed := make([]domain.TelemetryReading, 0, len(records)*len(metricCols))
	rowsParsed := 0
	var minTS, maxTS time.Time
	for _, row := range records[1:] {
		if tsIdx >= len(row) {
			continue
		}
		ts, ok := parseFlexibleCSVTimestamp(row[tsIdx])
		if !ok {
			continue
		}
		rowsParsed++
		if minTS.IsZero() || ts.Before(minTS) {
			minTS = ts
		}
		if maxTS.IsZero() || ts.After(maxTS) {
			maxTS = ts
		}
		for colIdx, spec := range metricCols {
			if colIdx >= len(row) {
				continue
			}
			valStr := strings.TrimSpace(row[colIdx])
			if valStr == "" {
				continue
			}
			val, err := strconv.ParseFloat(valStr, 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				continue
			}
			v := val
			parsed = append(parsed, domain.TelemetryReading{
				DeviceID:     targetDev.ID,
				ExternalID:   targetDev.ExternalID,
				SourceCode:   targetDev.SourceCode,
				Metric:       spec.metric,
				Value:        &v,
				Unit:         spec.unit,
				TimestampUTC: ts,
			})
		}
	}

	inserted := h.store.BulkIngestReadings(targetProj, parsed)
	now := time.Now().UTC()
	h.store.AppendAudit(domain.AuditEntry{
		ID:            "aud-" + generateID()[:12],
		TimestampUTC:  now,
		Actor:         "admin",
		Action:        "TELEMETRY_CSV_IMPORTED",
		ResourceType:  "telemetry",
		ResourceID:    targetDev.ID,
		CorrelationID: cid,
		Details:       fmt.Sprintf("Imported %d rows (%d new readings) into %s (%s)", rowsParsed, inserted, targetDev.Name, targetDev.ExternalID),
	})
	if h.hub != nil {
		h.hub.Broadcast(realtime.Event{Type: "sync_update", TimestampUTC: now, Payload: map[string]any{"project_id": targetProj, "device_id": targetDev.ID, "source": "csv_import"}})
	}
	fromStr, toStr := "", ""
	if !minTS.IsZero() {
		fromStr = minTS.Format(time.RFC3339)
		toStr = maxTS.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project_id":        targetProj,
		"device_id":         targetDev.ID,
		"device_name":       targetDev.Name,
		"external_id":       targetDev.ExternalID,
		"rows_parsed":       rowsParsed,
		"readings_parsed":   len(parsed),
		"readings_inserted": inserted,
		"from_utc":          fromStr,
		"to_utc":            toStr,
	})
}

type compositeCompareRow struct {
	DeviceTimeUTC   string   `json:"device_time_utc"`
	ForecastTimeUTC string   `json:"forecast_time_utc"`
	MetricA         string   `json:"metric_a"`
	MetricB         string   `json:"metric_b"`
	SourceAName     string   `json:"source_a_name"`
	SourceBName     string   `json:"source_b_name"`
	ValueA          *float64 `json:"value_a"`
	UnitA           string   `json:"unit_a"`
	ValueB          *float64 `json:"value_b"`
	UnitB           string   `json:"unit_b"`
	AbsDiff         float64  `json:"abs_diff"`
	PctDiff         float64  `json:"pct_diff"`
	Missing         bool     `json:"missing"`
}

func canonicalCompareMetric(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "atmos_pressure", "msl_pressure", "pressure":
		return "pressure"
	case "rainfall", "precipitation_1h":
		return "precipitation_1h"
	case "dewpoint_avg", "dew_point":
		return "dew_point"
	case "humidity_avg", "humidity":
		return "humidity"
	case "temperature_avg", "temperature":
		return "temperature"
	case "wind_speed_avg", "wind_speed":
		return "wind_speed"
	default:
		return strings.ToLower(strings.TrimSpace(m))
	}
}

func forecastStepValue(st domain.ForecastStep, metric string) (float64, string, bool) {
	switch strings.ToLower(strings.TrimSpace(metric)) {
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
	case "pressure", "atmos_pressure", "msl_pressure":
		if st.Pressure != nil {
			return *st.Pressure, "hPa", true
		}
	case "cloud_cover":
		if st.CloudCover != nil {
			return *st.CloudCover, "%", true
		}
	case "precipitation_1h", "rainfall":
		if st.Precipitation1h != nil {
			return *st.Precipitation1h, "mm", true
		}
	case "uv_index":
		if st.UVIndex != nil {
			return *st.UVIndex, "UV", true
		}
	}
	return 0, "", false
}

func (h *Handler) buildCompositeCompareRows(ctx context.Context, token, metricFilter string, hours int, cid string) ([]compositeCompareRow, error) {
	claims, err := h.tokens.DecodeCompositeToken(token)
	if err != nil {
		return nil, err
	}
	if hours <= 0 {
		hours = 720
	}
	// Resolve device & forecast maps keyed by source ID ("dev:<tok>" / "fc:<tok>")
	type devSrc struct {
		projID string
		dev    domain.Device
	}
	type fcSrc struct {
		name  string
		steps []domain.ForecastStep
	}
	devMap := make(map[string]devSrc)
	fcMap := make(map[string]fcSrc)
	var firstDevID, firstFcID string
	for _, ref := range claims.Devices {
		tok, err := h.tokens.EncodeDeviceToken(ref.ProjectID, ref.DeviceID)
		if err != nil {
			continue
		}
		for _, d := range h.store.GetDevices(ref.ProjectID) {
			if d.ID == ref.DeviceID {
				sid := "dev:" + tok
				devMap[sid] = devSrc{projID: ref.ProjectID, dev: d}
				if firstDevID == "" {
					firstDevID = sid
				}
				break
			}
		}
	}
	for _, ref := range claims.Forecasts {
		tok, err := h.tokens.EncodeForecastToken(ref.ProjectID, ref.Latitude, ref.Longitude)
		if err != nil {
			continue
		}
		bundle := h.store.GetForecast(ref.ProjectID)
		name := ref.ProjectID + " Forecast"
		var steps []domain.ForecastStep
		if bundle != nil {
			if bundle.MetNorway.Location != nil && strings.TrimSpace(bundle.MetNorway.Location.Name) != "" {
				name = bundle.MetNorway.Location.Name
			}
			steps = bundle.MetNorway.Steps
		}
		sid := "fc:" + tok
		fcMap[sid] = fcSrc{name: name, steps: steps}
		if firstFcID == "" {
			firstFcID = sid
		}
	}

	var pairs []domain.CompositeComparePair
	if saved, ok := h.store.GetSavedCompositeByToken(token); ok && len(saved.ComparePairs) > 0 {
		pairs = saved.ComparePairs
	} else if firstDevID != "" && firstFcID != "" {
		for _, auto := range [][2]string{
			{"temperature", "temperature"},
			{"humidity", "humidity"},
			{"atmos_pressure", "pressure"},
			{"wind_speed", "wind_speed"},
			{"dew_point", "dew_point"},
			{"rainfall", "precipitation_1h"},
			{"uv_index", "uv_index"},
		} {
			pairs = append(pairs, domain.CompositeComparePair{
				ID: "auto-" + auto[0], SourceA: firstDevID, MetricA: auto[0], SourceB: firstFcID, MetricB: auto[1],
			})
		}
	}

	filtNorm := strings.ToLower(strings.TrimSpace(metricFilter))
	filtCanon := canonicalCompareMetric(filtNorm)
	if filtNorm != "" && filtNorm != "all" && firstDevID != "" && firstFcID != "" {
		hasActive := false
		for _, p := range pairs {
			if strings.EqualFold(p.MetricA, filtNorm) || strings.EqualFold(p.MetricB, filtNorm) ||
				canonicalCompareMetric(p.MetricA) == filtCanon || canonicalCompareMetric(p.MetricB) == filtCanon {
				hasActive = true
				break
			}
		}
		if !hasActive {
			pairs = append(pairs, domain.CompositeComparePair{
				ID: "active-" + filtNorm, SourceA: firstDevID, MetricA: filtNorm, SourceB: firstFcID, MetricB: filtCanon,
			})
		}
	}

	const maxMatchDelta = 30 * time.Minute
	nowUTC := time.Now().UTC()
	toPersist := make([]domain.CompositeCompareRecord, 0)
	histCache := make(map[string][]domain.TelemetryReading)

	type matchCandidate struct {
		step   domain.ForecastStep
		valB   float64
		unitB  string
		read   domain.TelemetryReading
		delta  time.Duration
		fcKey  string
		devKey string
	}

	for _, p := range pairs {
		ds, okDev := devMap[p.SourceA]
		fs, okFc := fcMap[p.SourceB]
		if !okDev {
			continue
		}
		hist, ok := histCache[p.SourceA]
		if !ok {
			hist = h.svc.GetTelemetryHistory(ctx, ds.projID, ds.dev.ID, hours, cid)
			histCache[p.SourceA] = hist
		}
		fcName := p.SourceB
		var steps []domain.ForecastStep
		if okFc {
			fcName = "[DB] " + fs.name
			steps = fs.steps
		}
		// Enforce strict 1-to-1 matching within ±30m so each device reading matches at most one forecast hour.
		bestByDevTS := make(map[string]matchCandidate)
		for j := range steps {
			st := &steps[j]
			if st.TimeUTC.IsZero() {
				continue
			}
			valB, unitB, hasVal := forecastStepValue(*st, p.MetricB)
			if !hasVal {
				continue
			}
			var bestRead *domain.TelemetryReading
			var bestDelta time.Duration
			for i := range hist {
				r := &hist[i]
				if r.Value == nil || !strings.EqualFold(r.Metric, p.MetricA) {
					continue
				}
				d := r.TimestampUTC.Sub(st.TimeUTC)
				if d < 0 {
					d = -d
				}
				if d <= maxMatchDelta && (bestRead == nil || d < bestDelta) {
					bestRead = r
					bestDelta = d
				}
			}
			if bestRead == nil {
				continue
			}
			fcKey := st.TimeUTC.UTC().Format(time.RFC3339)
			devKey := bestRead.TimestampUTC.UTC().Format(time.RFC3339)
			cand := matchCandidate{
				step:   *st,
				valB:   valB,
				unitB:  unitB,
				read:   *bestRead,
				delta:  bestDelta,
				fcKey:  fcKey,
				devKey: devKey,
			}
			prev, exists := bestByDevTS[devKey]
			if !exists || cand.delta < prev.delta || (cand.delta == prev.delta && cand.fcKey < prev.fcKey) {
				bestByDevTS[devKey] = cand
			}
		}
		for _, cand := range bestByDevTS {
			valA := *cand.read.Value
			vb := cand.valB
			pct := 0.0
			if math.Abs(cand.valB) > 1e-9 {
				pct = math.Abs(valA-cand.valB) / math.Abs(cand.valB) * 100.0
			}
			recID := sha256Hex(fmt.Sprintf("%s|%s|%s|%s|%s|%s", token, p.SourceA, p.MetricA, p.SourceB, p.MetricB, cand.fcKey))[:24]
			toPersist = append(toPersist, domain.CompositeCompareRecord{
				ID:              recID,
				ModuleToken:     token,
				SourceA:         p.SourceA,
				SourceAName:     "[TB] " + ds.dev.Name,
				MetricA:         p.MetricA,
				SourceB:         p.SourceB,
				SourceBName:     fcName,
				MetricB:         p.MetricB,
				DeviceTimeUTC:   cand.devKey,
				ForecastTimeUTC: cand.fcKey,
				ValueA:          &valA,
				UnitA:           cand.read.Unit,
				ValueB:          &vb,
				UnitB:           cand.unitB,
				AbsDiff:         valA - cand.valB,
				PctDiff:         pct,
				Missing:         false,
				RecordedAtUTC:   nowUTC,
			})
		}
	}

	if len(toPersist) > 0 {
		h.store.UpsertCompositeCompareRecords(toPersist)
	}

	persisted := h.store.ListCompositeCompareRecords(token)
	rows := make([]compositeCompareRow, 0, len(persisted))
	for _, rec := range persisted {
		if filtNorm != "" && filtNorm != "all" {
			if !strings.EqualFold(rec.MetricA, filtNorm) && !strings.EqualFold(rec.MetricB, filtNorm) &&
				canonicalCompareMetric(rec.MetricA) != filtCanon && canonicalCompareMetric(rec.MetricB) != filtCanon {
				continue
			}
		}
		rows = append(rows, compositeCompareRow{
			DeviceTimeUTC:   rec.DeviceTimeUTC,
			ForecastTimeUTC: rec.ForecastTimeUTC,
			MetricA:         rec.MetricA,
			MetricB:         rec.MetricB,
			SourceAName:     rec.SourceAName,
			SourceBName:     rec.SourceBName,
			ValueA:          rec.ValueA,
			UnitA:           rec.UnitA,
			ValueB:          rec.ValueB,
			UnitB:           rec.UnitB,
			AbsDiff:         rec.AbsDiff,
			PctDiff:         rec.PctDiff,
			Missing:         rec.Missing,
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ForecastTimeUTC != rows[j].ForecastTimeUTC {
			return rows[i].ForecastTimeUTC > rows[j].ForecastTimeUTC
		}
		return rows[i].DeviceTimeUTC > rows[j].DeviceTimeUTC
	})
	return rows, nil
}

// GetCompositeCompare returns time-aligned device vs forecast comparison rows filtered by active metric.
func (h *Handler) GetCompositeCompare(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	metric := strings.TrimSpace(r.URL.Query().Get("metric"))
	hours := parseHoursParam(r, 720, 720)
	page, pageSize := parsePageParams(r, 5)
	if pageSize > 100 {
		pageSize = 100
	}
	rows, err := h.buildCompositeCompareRows(r.Context(), tok, metric, hours, cid)
	if err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_COMPOSITE_TOKEN", err.Error(), cid)
		return
	}
	sortBy := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort_by")))
	sortDir := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort_dir")))
	if sortBy != "" || sortDir != "" {
		asc := sortDir == "asc"
		cmpFloatPtr := func(pa, pb *float64) (int, bool) {
			if pa == nil && pb == nil {
				return 0, false
			}
			if pa == nil {
				return 1, true
			}
			if pb == nil {
				return -1, true
			}
			if *pa == *pb {
				return 0, false
			}
			if asc {
				if *pa < *pb {
					return -1, true
				}
				return 1, true
			}
			if *pa > *pb {
				return -1, true
			}
			return 1, true
		}
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			switch sortBy {
			case "source_a":
				if a.SourceAName != b.SourceAName {
					if asc {
						return a.SourceAName < b.SourceAName
					}
					return a.SourceAName > b.SourceAName
				}
			case "source_b":
				if a.SourceBName != b.SourceBName {
					if asc {
						return a.SourceBName < b.SourceBName
					}
					return a.SourceBName > b.SourceBName
				}
			case "value_a":
				if c, ok := cmpFloatPtr(a.ValueA, b.ValueA); ok {
					return c < 0
				}
			case "value_b":
				if c, ok := cmpFloatPtr(a.ValueB, b.ValueB); ok {
					return c < 0
				}
			case "diff":
				if a.AbsDiff != b.AbsDiff {
					if asc {
						return a.AbsDiff < b.AbsDiff
					}
					return a.AbsDiff > b.AbsDiff
				}
			case "pct":
				if a.PctDiff != b.PctDiff {
					if asc {
						return a.PctDiff < b.PctDiff
					}
					return a.PctDiff > b.PctDiff
				}
			}
			if asc {
				return a.DeviceTimeUTC < b.DeviceTimeUTC
			}
			return a.DeviceTimeUTC > b.DeviceTimeUTC
		})
	}
	total := len(rows)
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
		"items":         rows[start:end],
		"active_metric": metric,
		"total_rows":    total,
		"pagination": domain.PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			TotalCount: total,
			TotalPages: totalPages,
		},
	})
}

// ExportCompositeCompareCSV exports time-aligned comparison rows as an Excel-compatible UTF-8 BOM CSV file.
func (h *Handler) ExportCompositeCompareCSV(w http.ResponseWriter, r *http.Request) {
	cid := GetCorrelationID(r.Context())
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	metric := "all"
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("scope")), "active") {
		if m := strings.TrimSpace(r.URL.Query().Get("metric")); m != "" {
			metric = m
		}
	}
	hours := parseHoursParam(r, 720, 720)
	rows, err := h.buildCompositeCompareRows(r.Context(), tok, metric, hours, cid)
	if err != nil {
		WriteProblemJSON(w, http.StatusBadRequest, "INVALID_COMPOSITE_TOKEN", err.Error(), cid)
		return
	}

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM so Microsoft Excel opens Vietnamese headers cleanly
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"Thời gian thiết bị (UTC+7)",
		"Thông số",
		"Nguồn A (Thiết bị)",
		"Giá trị A",
		"Đơn vị A",
		"Nguồn B (Dự báo)",
		"Thời gian dự báo (UTC+7)",
		"Giá trị B",
		"Đơn vị B",
		"Chênh lệch",
		"Sai lệch (%)",
	})
	fmtVN := func(iso string) string {
		if t, perr := time.Parse(time.RFC3339, iso); perr == nil {
			return t.Add(7 * time.Hour).Format("02/01/2006 15:04")
		}
		return ""
	}
	for _, row := range rows {
		valAStr := ""
		if row.ValueA != nil {
			valAStr = fmt.Sprintf("%.2f", *row.ValueA)
		}
		valBStr := ""
		diffStr := "0.00"
		pctStr := "0.00"
		if !row.Missing && row.ValueB != nil {
			valBStr = fmt.Sprintf("%.2f", *row.ValueB)
			diffStr = fmt.Sprintf("%.2f", row.AbsDiff)
			pctStr = fmt.Sprintf("%.2f", row.PctDiff)
		}
		_ = cw.Write([]string{
			fmtVN(row.DeviceTimeUTC),
			row.MetricA,
			row.SourceAName,
			valAStr,
			row.UnitA,
			row.SourceBName,
			fmtVN(row.ForecastTimeUTC),
			valBStr,
			row.UnitB,
			diffStr,
			pctStr,
		})
	}
	cw.Flush()

	filename := "axistech_so_sanh_thiet_bi_du_bao.csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
