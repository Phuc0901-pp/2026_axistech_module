package api

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"net/http"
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
