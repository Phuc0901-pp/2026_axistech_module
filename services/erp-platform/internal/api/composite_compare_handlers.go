package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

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
	case "rainfall", "rainfall_1h", "precipitation_1h":
		return "precipitation_1h"
	case "dewpoint_avg", "dew_point":
		return "dew_point"
	case "humidity_avg", "humidity":
		return "humidity"
	case "temperature_avg", "temperature":
		return "temperature"
	case "wind_speed_avg", "wind_speed":
		return "wind_speed"
	case "wind_gust", "wind_speed_max":
		return "wind_gust"
	case "wind_direction", "wind_dir":
		return "wind_direction"
	case "delta_t":
		return "delta_t"
	case "uv_index":
		return "uv_index"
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
	case "delta_t":
		if st.DeltaT != nil {
			return *st.DeltaT, "°C", true
		}
	case "humidity":
		if st.Humidity != nil {
			return *st.Humidity, "%", true
		}
	case "wind_speed":
		if st.WindSpeed != nil {
			return *st.WindSpeed, "km/h", true
		}
	case "wind_gust":
		if st.WindGust != nil {
			return *st.WindGust, "km/h", true
		}
	case "wind_direction":
		if st.WindDirection != nil {
			return *st.WindDirection, "°", true
		}
	case "pressure", "atmos_pressure", "msl_pressure":
		if st.Pressure != nil {
			return *st.Pressure, "hPa", true
		}
	case "cloud_cover":
		if st.CloudCover != nil {
			return *st.CloudCover, "%", true
		}
	case "precipitation_1h", "rainfall", "rainfall_1h":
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
		pairs = append([]domain.CompositeComparePair{}, saved.ComparePairs...)
	} else if firstDevID != "" && firstFcID != "" {
		for _, auto := range [][2]string{
			{"temperature", "temperature"},
			{"humidity", "humidity"},
			{"atmos_pressure", "pressure"},
			{"wind_speed", "wind_speed"},
			{"wind_gust", "wind_gust"},
			{"wind_direction", "wind_direction"},
			{"dew_point", "dew_point"},
			{"delta_t", "delta_t"},
			{"rainfall_1h", "precipitation_1h"},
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

	const maxMatchDelta = 10 * time.Minute
	nowUTC := time.Now().UTC()
	toPersist := make([]domain.CompositeCompareRecord, 0)
	// Index readings per device by canonical metric -> UTC hour bucket for O(N + steps) matching.
	histIndex := make(map[string]map[string]map[int64][]domain.TelemetryReading)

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
		devBuckets, ok := histIndex[p.SourceA]
		if !ok {
			hist := h.svc.GetTelemetryHistory(ctx, ds.projID, ds.dev.ID, hours, cid)
			if strings.EqualFold(ds.dev.SourceCode, "weather") && len(hist) > 0 {
				if hourly := deriveHourlyRainfallReadings(hist); len(hourly) > 0 {
					hist = append(append([]domain.TelemetryReading{}, hist...), hourly...)
				}
			}
			devBuckets = make(map[string]map[int64][]domain.TelemetryReading)
			for i := range hist {
				r := hist[i]
				if r.Value == nil || r.TimestampUTC.IsZero() {
					continue
				}
				ck := canonicalCompareMetric(r.Metric)
				hrUnix := r.TimestampUTC.UTC().Truncate(time.Hour).Unix()
				if devBuckets[ck] == nil {
					devBuckets[ck] = make(map[int64][]domain.TelemetryReading)
				}
				devBuckets[ck][hrUnix] = append(devBuckets[ck][hrUnix], r)
			}
			histIndex[p.SourceA] = devBuckets
		}
		fcName := p.SourceB
		var steps []domain.ForecastStep
		if okFc {
			fcName = "[DB] " + fs.name
			steps = fs.steps
		}
		canonA := canonicalCompareMetric(p.MetricA)
		hourMap := devBuckets[canonA]
		if len(hourMap) == 0 {
			continue
		}
		// Match strictly within ±10m of a reached (non-future) forecast hour (excludes XX:11–XX:49).
		bestByDevTS := make(map[string]matchCandidate)
		for j := range steps {
			st := &steps[j]
			if st.TimeUTC.IsZero() || st.TimeUTC.After(nowUTC) {
				continue
			}
			valB, unitB, hasVal := forecastStepValue(*st, p.MetricB)
			if !hasVal {
				continue
			}
			stHour := st.TimeUTC.UTC().Truncate(time.Hour).Unix()
			var bestRead *domain.TelemetryReading
			var bestDelta time.Duration
			var bestExact bool
			for _, hk := range [3]int64{stHour - 3600, stHour, stHour + 3600} {
				bucket := hourMap[hk]
				for i := range bucket {
					r := &bucket[i]
					d := r.TimestampUTC.Sub(st.TimeUTC)
					if d < 0 {
						d = -d
					}
					if d > maxMatchDelta {
						continue
					}
					exact := strings.EqualFold(r.Metric, p.MetricA)
					if bestRead == nil || (exact && !bestExact) || (exact == bestExact && d < bestDelta) {
						bestRead = r
						bestDelta = d
						bestExact = exact
					}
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
		if devTS, err1 := time.Parse(time.RFC3339, rec.DeviceTimeUTC); err1 == nil {
			if fcTS, err2 := time.Parse(time.RFC3339, rec.ForecastTimeUTC); err2 == nil {
				d := devTS.Sub(fcTS)
				if d < 0 {
					d = -d
				}
				if fcTS.After(nowUTC) || d > maxMatchDelta {
					continue
				}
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
