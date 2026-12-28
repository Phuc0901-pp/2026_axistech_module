package api

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

func TestGUT097_DeviceTableMinutePaginationAndCompareHistoryPersistence(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID

	// 1. Seed 12 humidity readings across 6 distinct minutes (2 readings per minute, 10s apart).
	base := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	bulk := make([]domain.TelemetryReading, 0, 12)
	for m := 0; m < 6; m++ {
		for s := 0; s < 2; s++ {
			v := 60.0 + float64(m) + float64(s)*0.5
			bulk = append(bulk, domain.TelemetryReading{
				DeviceID:     devID,
				Metric:       "humidity",
				Value:        &v,
				Unit:         "%",
				TimestampUTC: base.Add(time.Duration(m)*time.Minute + time.Duration(s*10)*time.Second),
			})
		}
	}
	store.BulkIngestReadings(pid, bulk)

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if len(cat.Devices) == 0 || len(cat.Forecasts) == 0 {
		t.Fatalf("expected catalog device & forecast, got %+v", cat)
	}

	devRec := httptest.NewRecorder()
	router.ServeHTTP(devRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?metric=humidity&page=1&page_size=5&hours=720", nil))
	if devRec.Code != http.StatusOK {
		t.Fatalf("device module page 1 failed: %d %s", devRec.Code, devRec.Body.String())
	}
	var devOut struct {
		Table struct {
			Total int                       `json:"total"`
			Rows  []domain.TelemetryReading `json:"rows"`
		} `json:"table"`
	}
	_ = json.Unmarshal(devRec.Body.Bytes(), &devOut)
	if devOut.Table.Total != 6 || len(devOut.Table.Rows) != 5 {
		t.Fatalf("expected 5 minute-deduped rows on page 1 (total 6), got len=%d total=%d", len(devOut.Table.Rows), devOut.Table.Total)
	}
	if !devOut.Table.Rows[0].TimestampUTC.After(devOut.Table.Rows[4].TimestampUTC) {
		t.Fatalf("expected newest-first order on page 1, got first=%s last=%s", devOut.Table.Rows[0].TimestampUTC, devOut.Table.Rows[4].TimestampUTC)
	}

	devRec2 := httptest.NewRecorder()
	router.ServeHTTP(devRec2, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?metric=humidity&page=2&page_size=5&hours=720", nil))
	var devOut2 struct {
		Table struct {
			Rows []domain.TelemetryReading `json:"rows"`
		} `json:"table"`
	}
	_ = json.Unmarshal(devRec2.Body.Bytes(), &devOut2)
	if len(devOut2.Table.Rows) != 1 {
		t.Fatalf("expected 1 row on page 2, got %d", len(devOut2.Table.Rows))
	}

	// 2. Persist composite comparison history across rolling forecast updates & export ALL stored rows.
	t1FC := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	t2FC := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	vT1Dev, vT2Dev := 29.5, 31.2
	vT1FC, vT2FC := 29.0, 30.0
	fLat, fLon := 11.69, 106.84
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "temperature", Value: &vT1Dev, Unit: "°C", TimestampUTC: t1FC.Add(3 * time.Minute)},
		{DeviceID: devID, Metric: "temperature", Value: &vT2Dev, Unit: "°C", TimestampUTC: t2FC.Add(2 * time.Minute)},
	})
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps:    []domain.ForecastStep{{TimeUTC: t1FC, Temperature: &vT1FC}},
		},
	})

	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP97","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	// First compare persists T1 (09:00Z).
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&hours=720", nil))
	if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), "2026-12-21T09:00:00Z") {
		t.Fatalf("first compare did not persist T1: %d %s", rec1.Code, rec1.Body.String())
	}

	// Replace forecast with only T2 (12:00Z); T1 must still be exported from DB history.
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps:    []domain.ForecastStep{{TimeUTC: t2FC, Temperature: &vT2FC}},
		},
	})

	expRec := httptest.NewRecorder()
	router.ServeHTTP(expRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare/export.csv?token="+url.QueryEscape(cmpOut.Token)+"&metric=all&hours=720", nil))
	csvBody := expRec.Body.String()
	if expRec.Code != http.StatusOK || !strings.Contains(csvBody, "21/12/2026 16:00") || !strings.Contains(csvBody, "21/12/2026 19:00") {
		t.Fatalf("expected export CSV to include both historical T1 (16:00 UTC+7) and new T2 (19:00 UTC+7), got code=%d body=%s", expRec.Code, csvBody)
	}
}

func TestGUT098_VietnameseWindOrderAndChartTouchLightbox(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}

	iconsJS := fetch("/js/icons.js")
	for _, tok := range []string{
		"info.labelVi",
		"sortMetrics",
		"rainfall_last_24hrs",
		"rainfall_total",
		"wind_direction",
		"wind_gust",
		"wind_speed",
		"atmos_pressure",
		"msl_pressure",
		"dew_point",
		"solar_radiation",
		"uv_index",
		"delta_t",
		"signal_strength_dbm",
		"battery_pct",
	} {
		if !strings.Contains(iconsJS, tok) {
			t.Fatalf("icons.js missing %q", tok)
		}
	}

	chartsJS := fetch("/js/charts.js")
	if strings.Contains(chartsJS, "color:${theme.accent}") {
		t.Fatal("charts.js still has undefined theme.accent in hover tooltip")
	}
	for _, tok := range []string{"ev.touches.length === 2", "isTouchScrubbing", "Math.min(620"} {
		if !strings.Contains(chartsJS, tok) {
			t.Fatalf("charts.js missing %q", tok)
		}
	}

	chartsCSS := fetch("/css/charts-interactive.css")
	for _, tok := range []string{"width: min(1440px, 95vw);", "touch-action: none;"} {
		if !strings.Contains(chartsCSS, tok) {
			t.Fatalf("charts-interactive.css missing %q", tok)
		}
	}

	// Verify backend returns available_metrics in canonical 3-page order.
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID
	ts := time.Now().UTC().Add(-5 * time.Minute)
	v := 10.0
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "battery_pct", Value: &v, Unit: "%", TimestampUTC: ts},
		{DeviceID: devID, Metric: "temperature", Value: &v, Unit: "°C", TimestampUTC: ts},
		{DeviceID: devID, Metric: "wind_direction", Value: &v, Unit: "deg", TimestampUTC: ts},
		{DeviceID: devID, Metric: "humidity", Value: &v, Unit: "%", TimestampUTC: ts},
	})
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct{ Token string `json:"token"` } `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	devRec := httptest.NewRecorder()
	router.ServeHTTP(devRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?hours=24", nil))
	var devOut struct {
		AvailableMetrics []string `json:"available_metrics"`
	}
	_ = json.Unmarshal(devRec.Body.Bytes(), &devOut)
	if len(devOut.AvailableMetrics) < 4 {
		t.Fatalf("expected at least 4 metrics, got %v", devOut.AvailableMetrics)
	}
	if devOut.AvailableMetrics[0] != "temperature" || devOut.AvailableMetrics[len(devOut.AvailableMetrics)-1] != "battery_pct" {
		t.Fatalf("expected temperature first and battery_pct last, got %v", devOut.AvailableMetrics)
	}
}

func TestGUT099_AllSourceFilesUnder800Lines(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", "..", "..", ".."))
	skipDirs := map[string]bool{
		".git": true, ".venv": true, ".gocache": true, ".gopath": true,
		"vendor": true, "__pycache__": true, "node_modules": true,
	}
	checkExts := map[string]bool{
		".go": true, ".js": true, ".css": true, ".py": true, ".html": true, ".sql": true,
	}
	var offenders []string
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !checkExts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		lines := bytes.Count(raw, []byte{'\n'})
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			lines++
		}
		if lines > 800 {
			rel, _ := filepath.Rel(repoRoot, path)
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo root failed: %v", err)
	}
	if len(offenders) > 0 {
		t.Fatalf("source files exceeding 800 lines: %v", offenders)
	}

	_, _, router := newGovWaveTestEnv(t)
	for _, route := range []string{"/", "/js/app.js", "/js/charts.js", "/js/module-view.js", "/css/app.css", "/img/logo.png"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s expected 200 non-empty bundled asset, got code=%d len=%d", route, rec.Code, rec.Body.Len())
		}
	}
	mvRec := httptest.NewRecorder()
	router.ServeHTTP(mvRec, httptest.NewRequest(http.MethodGet, "/module-view.html", nil))
	mvHTML := mvRec.Body.String()
	if mvRec.Code != http.StatusOK || !strings.Contains(mvHTML, "standalone-logo-img") || !strings.Contains(mvHTML, "standalone-auth-logo") || !strings.Contains(mvHTML, "standalone-brand-sep") {
		t.Fatalf("module-view.html missing clean brand header classes (code=%d)", mvRec.Code)
	}
	mvJSRec := httptest.NewRecorder()
	router.ServeHTTP(mvJSRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	mvJS := mvJSRec.Body.String()
	if strings.Contains(mvJS, "· Batt:") || strings.Contains(mvJS, "· RSSI:") {
		t.Fatal("module-view.js must not show Batt or RSSI inside standalone header subtitle")
	}
}

func TestGUT100_TableSortingServerAndClient(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID
	t0 := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	v1, v2, v3 := 25.0, 35.0, 29.0
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "temperature", Value: &v1, Unit: "°C", TimestampUTC: t0},
		{DeviceID: devID, Metric: "temperature", Value: &v2, Unit: "°C", TimestampUTC: t0.Add(1 * time.Hour)},
		{DeviceID: devID, Metric: "temperature", Value: &v3, Unit: "°C", TimestampUTC: t0.Add(2 * time.Hour)},
	})
	fLat, fLon := 11.69, 106.84
	f1, f2 := 26.0, 30.0
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps: []domain.ForecastStep{
				{TimeUTC: t0, Temperature: &f1},
				{TimeUTC: t0.Add(1 * time.Hour), Temperature: &f2},
			},
		},
	})

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)

	// 1. Device module sort_by=value asc/desc
	for _, tc := range []struct {
		dir  string
		want float64
	}{{"asc", 25.0}, {"desc", 35.0}} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+url.PathEscape(cat.Devices[0].Token)+"?metric=temperature&sort_by=value&sort_dir="+tc.dir+"&hours=720", nil))
		var out struct {
			Table struct {
				Rows []domain.TelemetryReading `json:"rows"`
			} `json:"table"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Table.Rows) < 3 || out.Table.Rows[0].Value == nil || *out.Table.Rows[0].Value != tc.want {
			t.Fatalf("device sort_by=value %s want first=%v, got %+v", tc.dir, tc.want, out.Table.Rows)
		}
	}

	// 2. Forecast module sort_by=time asc/desc
	fcAsc := httptest.NewRecorder()
	router.ServeHTTP(fcAsc, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/"+url.PathEscape(cat.Forecasts[0].Token)+"?metric=temperature&sort_by=time&sort_dir=asc", nil))
	var fcOut struct {
		Table struct {
			Rows []struct {
				TimeUTC string `json:"time_utc"`
			} `json:"rows"`
		} `json:"table"`
	}
	_ = json.Unmarshal(fcAsc.Body.Bytes(), &fcOut)
	if len(fcOut.Table.Rows) < 2 || fcOut.Table.Rows[0].TimeUTC > fcOut.Table.Rows[1].TimeUTC {
		t.Fatalf("forecast sort_by=time asc failed: %+v", fcOut.Table.Rows)
	}

	// 3. Composite compare sort_by=pct desc
	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP100","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)
	cmpList := httptest.NewRecorder()
	router.ServeHTTP(cmpList, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&sort_by=pct&sort_dir=desc", nil))
	var cOut struct {
		Items []struct {
			PctDiff float64 `json:"pct_diff"`
		} `json:"items"`
	}
	_ = json.Unmarshal(cmpList.Body.Bytes(), &cOut)
	if len(cOut.Items) < 2 || cOut.Items[0].PctDiff < cOut.Items[1].PctDiff {
		t.Fatalf("composite compare sort_by=pct desc failed: %+v", cOut.Items)
	}

	// 4. Frontend sort helper & CSS
	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if !strings.Contains(iconsRec.Body.String(), "ERPTableSort") || !strings.Contains(cssRec.Body.String(), ".sortable-th") {
		t.Fatal("missing ERPTableSort in icons.js or .sortable-th in app.css")
	}
}

func TestGUT104_CompareNonFutureWindowAndRainfallOnlyBadges(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	devID := store.GetDevices(pid)[0].ID

	nowHour := time.Now().UTC().Truncate(time.Hour)
	prevHour := nowHour.Add(-time.Hour)
	nextHour := nowHour.Add(time.Hour)
	vPrevDev, vM11, vEarlyDev, vM49, vM54, vPrevFC, vNowFC, vNextFC := 28.82, 29.10, 30.30, 30.40, 30.55, 29.0, 30.5, 31.0
	fLat, fLon := 11.69, 106.84
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: devID, Metric: "temperature", Value: &vPrevDev, Unit: "°C", TimestampUTC: prevHour.Add(2 * time.Minute)},
		{DeviceID: devID, Metric: "temperature", Value: &vM11, Unit: "°C", TimestampUTC: prevHour.Add(11 * time.Minute)},
		{DeviceID: devID, Metric: "temperature", Value: &vEarlyDev, Unit: "°C", TimestampUTC: prevHour.Add(37 * time.Minute)},
		{DeviceID: devID, Metric: "temperature", Value: &vM49, Unit: "°C", TimestampUTC: prevHour.Add(49 * time.Minute)},
		{DeviceID: devID, Metric: "temperature", Value: &vM54, Unit: "°C", TimestampUTC: prevHour.Add(54 * time.Minute)},
	})
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps: []domain.ForecastStep{
				{TimeUTC: prevHour, Temperature: &vPrevFC},
				{TimeUTC: nowHour, Temperature: &vNowFC},
				{TimeUTC: nextHour, Temperature: &vNextFC},
			},
		},
	})

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)

	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP104","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	// Seed a legacy out-of-window persisted record (16:26 vs 16:00) and verify read filter drops it.
	legacyA, legacyB := 29.92, 31.90
	store.UpsertCompositeCompareRecords([]domain.CompositeCompareRecord{{
		ID:              "legacy-26m",
		ModuleToken:     cmpOut.Token,
		SourceA:         "dev:" + cat.Devices[0].Token,
		SourceAName:     "[TB] Legacy",
		MetricA:         "temperature",
		SourceB:         "fc:" + cat.Forecasts[0].Token,
		SourceBName:     "[DB] Legacy",
		MetricB:         "temperature",
		DeviceTimeUTC:   prevHour.Add(26 * time.Minute).Format(time.RFC3339),
		ForecastTimeUTC: prevHour.Format(time.RFC3339),
		ValueA:          &legacyA,
		ValueB:          &legacyB,
		RecordedAtUTC:   prevHour.Add(26 * time.Minute),
	}})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric=temperature&hours=24", nil))
	var out struct {
		Items []struct {
			DeviceTimeUTC   string  `json:"device_time_utc"`
			ForecastTimeUTC string  `json:"forecast_time_utc"`
			ValueA          float64 `json:"value_a"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal compare: %v", err)
	}
	got := make(map[string]float64, len(out.Items))
	for _, it := range out.Items {
		got[it.ForecastTimeUTC] = it.ValueA
	}
	if len(out.Items) != 2 || got[prevHour.Format(time.RFC3339)] != vPrevDev || got[nowHour.Format(time.RFC3339)] != vM54 {
		t.Fatalf("expected only prevHour+2m->prevHour and prevHour+54m->nowHour (XX:11..XX:49 excluded), got %+v", out.Items)
	}

	for _, jsPath := range []string{"/js/module-view.js", "/js/app.js"} {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, jsPath, nil))
		body := r.Body.String()
		if !strings.Contains(body, `=== "precipitation_1h"`) {
			t.Fatalf("%s must gate 1h/6h interval badge strictly on precipitation_1h", jsPath)
		}
		if !strings.Contains(body, `/^(19|20)\d{2}-\d{2}-\d{2}$/`) {
			t.Fatalf("%s must guard date search against partial years while typing", jsPath)
		}
	}
}

func TestGUT105_UppercaseEmailRegisterActivateAndLogin(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct{ Token string `json:"token"` } `json:"devices"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	modTok := cat.Devices[0].Token
	pw := "UpperMail!2026"

	// 1. Register with leading uppercase & mixed-case domain + zero-width space
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register",
		strings.NewReader(`{"module_token":"`+modTok+`","full_name":"Phuc Test","email":"\u200bPhuc.User@TanBaoCorp.VN ","password":"`+pw+`"}`)))
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register uppercase email want 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	var regOut struct {
		Email                string `json:"email"`
		ActivationPreviewURL string `json:"activation_preview_url"`
	}
	if err := json.Unmarshal(regRec.Body.Bytes(), &regOut); err != nil {
		t.Fatalf("unmarshal register: %v", err)
	}
	if regOut.Email != "Phuc.User@TanBaoCorp.VN" {
		t.Fatalf("expected preserved typed email casing, got %q", regOut.Email)
	}

	// 2. Activate account
	actRec := httptest.NewRecorder()
	router.ServeHTTP(actRec, httptest.NewRequest(http.MethodGet, regOut.ActivationPreviewURL, nil))
	if actRec.Code != http.StatusOK {
		t.Fatalf("activate want 200, got %d", actRec.Code)
	}

	// 3. Login with uppercase email succeeds
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/auth/login",
		strings.NewReader(`{"module_token":"`+modTok+`","email":"PHUC.USER@TanBaoCorp.VN","password":"`+pw+`"}`)))
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login uppercase email want 200, got %d: %s", loginRec.Code, loginRec.Body.String())
	}

	// 4. Re-register with mixed case returns 409 EMAIL_EXISTS (no duplicate)
	dupRec := httptest.NewRecorder()
	router.ServeHTTP(dupRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register",
		strings.NewReader(`{"module_token":"`+modTok+`","full_name":"Dup","email":"Phuc.User@TanBaoCorp.vn","password":"`+pw+`"}`)))
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("duplicate mixed-case email want 409, got %d: %s", dupRec.Code, dupRec.Body.String())
	}
	if len(store.ListModuleUsers()) != 1 {
		t.Fatalf("expected 1 module user without duplicate, got %d", len(store.ListModuleUsers()))
	}
}

func TestGUT106_ForecastDashboardMetaAndAgTechBento(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	now := time.Now().UTC().Truncate(time.Hour)
	fTemp, fLat, fLon := 29.0, 11.69, 106.84
	steps := []domain.ForecastStep{
		{TimeUTC: now, IntervalHours: 1, IsNight: false, Temperature: &fTemp},
		{TimeUTC: now.Add(1 * time.Hour), IntervalHours: 1, IsNight: true, Temperature: &fTemp},
		{TimeUTC: now.Add(2 * time.Hour), IntervalHours: 1, IsNight: true, Temperature: &fTemp},
		{TimeUTC: now.Add(24 * time.Hour), IntervalHours: 6, IsNight: false, Temperature: &fTemp},
	}
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider:         "MET Norway",
			Status:           "CONNECTED",
			CurrentStepIndex: 0,
			Location:         &domain.ForecastLocation{Name: "Long Tân", Latitude: &fLat, Longitude: &fLon},
			Steps:            steps,
		},
	})

	// 1. /api/erp/v1/forecast returns additive dashboard_meta
	fcReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/forecast?project_id="+url.QueryEscape(pid), nil)
	fcReq.Header.Set("X-API-Key", "gov-wave-key")
	fcRec := httptest.NewRecorder()
	router.ServeHTTP(fcRec, fcReq)
	if fcRec.Code != http.StatusOK {
		t.Fatalf("GET /api/erp/v1/forecast want 200, got %d: %s", fcRec.Code, fcRec.Body.String())
	}
	var fcOut struct {
		DashboardMeta struct {
			Transition6hUTC string              `json:"transition_6h_utc"`
			NightBands      []map[string]string `json:"night_bands"`
			DayDividersUTC  []string            `json:"day_dividers_utc"`
		} `json:"dashboard_meta"`
	}
	if err := json.Unmarshal(fcRec.Body.Bytes(), &fcOut); err != nil {
		t.Fatalf("unmarshal forecast: %v", err)
	}
	if fcOut.DashboardMeta.Transition6hUTC != now.Add(24*time.Hour).Format(time.RFC3339) {
		t.Fatalf("unexpected transition_6h_utc: %q", fcOut.DashboardMeta.Transition6hUTC)
	}
	if len(fcOut.DashboardMeta.NightBands) != 1 {
		t.Fatalf("expected 1 contiguous night band, got %+v", fcOut.DashboardMeta.NightBands)
	}
	if len(fcOut.DashboardMeta.DayDividersUTC) < 1 {
		t.Fatalf("expected at least 1 day divider, got %+v", fcOut.DashboardMeta.DayDividersUTC)
	}

	// 2. /api/tbsgagtech/v1/modules/forecast/{token} also returns dashboard_meta
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	modRec := httptest.NewRecorder()
	router.ServeHTTP(modRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/"+url.PathEscape(cat.Forecasts[0].Token), nil))
	if modRec.Code != http.StatusOK || !strings.Contains(modRec.Body.String(), `"dashboard_meta"`) || !strings.Contains(modRec.Body.String(), `"transition_6h_utc"`) {
		t.Fatalf("module forecast missing dashboard_meta: %d", modRec.Code)
	}

	// 3. Frontend bundles expose ERPAgTechViz, Bento CSS, and distinct rainfall_last_24hrs label
	chartsRec := httptest.NewRecorder()
	router.ServeHTTP(chartsRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	for _, tok := range []string{"ERPAgTechViz", "renderWeatherBentoHtml", "renderWindCompassSVG", "renderUVArcSVG", "renderForecastNineDayHtml"} {
		if !strings.Contains(chartsRec.Body.String(), tok) {
			t.Fatalf("/js/charts.js missing %q", tok)
		}
	}
	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	for _, tok := range []string{".bento-hero", ".bento-card", ".fc-nine-grid"} {
		if !strings.Contains(cssRec.Body.String(), tok) {
			t.Fatalf("/css/app.css missing %q", tok)
		}
	}
	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	if !strings.Contains(iconsRec.Body.String(), "Lượng mưa 24 giờ qua") {
		t.Fatal("/js/icons.js must clearly distinguish rainfall_last_24hrs as 'Lượng mưa 24 giờ qua'")
	}
}

func TestGUT107_HourlyRainfallDerivationAndAllMetricCompare(t *testing.T) {
	// 1. deriveHourlyRainfallReadings turns flat-after-jump rainfall_last_24hrs into exact 0.40mm only at rain hour.
	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	mkR := func(minOff int, metric string, val float64) domain.TelemetryReading {
		v := val
		return domain.TelemetryReading{
			DeviceID:     "dev-w1",
			ExternalID:   "79DAAFB4",
			SourceCode:   "weather",
			Metric:       metric,
			Value:        &v,
			Unit:         "mm",
			TimestampUTC: base.Add(time.Duration(minOff) * time.Minute),
		}
	}
	legacyHist := []domain.TelemetryReading{
		mkR(0, "rainfall_last_24hrs", 0.0),
		mkR(60, "rainfall_last_24hrs", 0.0),
		mkR(110, "rainfall_last_24hrs", 0.4), // rain event at 11:50 UTC
		mkR(120, "rainfall_last_24hrs", 0.4), // flat 24h rolling sum at 12:00 UTC
		mkR(180, "rainfall_last_24hrs", 0.4), // flat 24h rolling sum at 13:00 UTC
		mkR(240, "rainfall_last_24hrs", 0.0), // dropped after 24h rolling window
	}
	hourly := deriveHourlyRainfallReadings(legacyHist)
	byHr := make(map[string]float64, len(hourly))
	for _, r := range hourly {
		if r.Metric != "rainfall_1h" || r.Value == nil {
			t.Fatalf("unexpected derived reading: %+v", r)
		}
		byHr[r.TimestampUTC.UTC().Format("15")] = *r.Value
	}
	if byHr["10"] != 0 || byHr["11"] != 0.4 || byHr["12"] != 0 || byHr["13"] != 0 || byHr["14"] != 0 {
		t.Fatalf("expected only hour 11 = 0.40 mm, got %+v", byHr)
	}

	// 2. GetCompositeCompare matches wind_gust, wind_direction, delta_t, pressure (via atmos_pressure), and precipitation_1h (via derived rainfall_1h).
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID
	dev := store.GetDevices(pid)[0]
	nowHr := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	f := func(v float64) *float64 { return &v }
	store.BulkIngestReadings(pid, []domain.TelemetryReading{
		{DeviceID: dev.ID, ExternalID: dev.ExternalID, SourceCode: "weather", Metric: "wind_gust", Value: f(21.5), Unit: "km/h", TimestampUTC: nowHr},
		{DeviceID: dev.ID, ExternalID: dev.ExternalID, SourceCode: "weather", Metric: "wind_direction", Value: f(135), Unit: "deg", TimestampUTC: nowHr},
		{DeviceID: dev.ID, ExternalID: dev.ExternalID, SourceCode: "weather", Metric: "delta_t", Value: f(4.2), Unit: "°C", TimestampUTC: nowHr},
		{DeviceID: dev.ID, ExternalID: dev.ExternalID, SourceCode: "weather", Metric: "atmos_pressure", Value: f(1011.2), Unit: "hPa", TimestampUTC: nowHr},
		{DeviceID: dev.ID, ExternalID: dev.ExternalID, SourceCode: "weather", Metric: "rainfall_last_24hrs", Value: f(0.0), Unit: "mm", TimestampUTC: nowHr.Add(-time.Hour)},
		{DeviceID: dev.ID, ExternalID: dev.ExternalID, SourceCode: "weather", Metric: "rainfall_last_24hrs", Value: f(0.4), Unit: "mm", TimestampUTC: nowHr},
	})
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider:         "MET Norway",
			Status:           "CONNECTED",
			CurrentStepIndex: 0,
			Location:         &domain.ForecastLocation{Name: "Test Point", Latitude: f(11.69), Longitude: f(106.85)},
			Steps: []domain.ForecastStep{{
				TimeUTC:         nowHr,
				IntervalHours:   1,
				WindGust:        f(20.0),
				WindDirection:   f(140.0),
				DeltaT:          f(4.0),
				Pressure:        f(1012.0),
				Precipitation1h: f(0.2),
			}},
		},
	})
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"CMP107","device_tokens":["`+cat.Devices[0].Token+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	for _, metric := range []string{"wind_gust", "wind_direction", "delta_t", "pressure", "precipitation_1h"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/compare?token="+url.QueryEscape(cmpOut.Token)+"&metric="+metric+"&hours=720", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total_rows":1`) {
			t.Fatalf("expected 1 matched compare row for metric=%s, got code=%d body=%s", metric, rec.Code, rec.Body.String())
		}
	}
}
