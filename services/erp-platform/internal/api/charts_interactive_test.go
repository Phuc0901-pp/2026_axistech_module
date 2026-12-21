package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGUT075_InteractiveChartZoomRangeMinMaxAvg(t *testing.T) {
	router, _ := setupTestRouter(t)

	fetchText := func(path string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	// 1. CSS & JS assets served HTTP 200 and referenced in both index.html and module-view.html
	chartsCSS := fetchText("/css/charts-interactive.css")
	chartsJS := fetchText("/js/charts.js")
	moduleViewJS := fetchText("/js/module-view.js")

	for _, htmlPath := range []string{"/index.html", "/module-view.html", "/tbsgagtech/v1/modules/devices/dev_demo"} {
		html := fetchText(htmlPath)
		for _, assetRef := range []string{"/css/charts-interactive.css", "/js/charts.js"} {
			if !strings.Contains(html, assetRef) {
				t.Fatalf("%s missing asset reference %q", htmlPath, assetRef)
			}
		}
	}

	// 2. charts.js exports, zoom/pan/range/scrubber/min-avg-max/touch contracts, zero inline handlers
	if !strings.Contains(chartsJS, "window.ERPCharts") {
		t.Fatal("charts.js missing window.ERPCharts namespace")
	}
	for _, exportName := range []string{
		"renderForecastChart",
		"renderExchangeChart",
		"renderSoilDepthHtml",
		"renderSoilNpkChart",
		"renderRealtimeSeries",
		"renderComponentChartsGrid",
	} {
		if !strings.Contains(chartsJS, exportName) {
			t.Fatalf("charts.js missing window.ERPCharts export %q", exportName)
		}
	}

	for _, zoomToken := range []string{
		`"zoom-in"`,
		`"zoom-out"`,
		`"reset"`,
		"applyZoomFactor",
		`"Zoom In"`,
		`"Zoom Out"`,
		`"Reset Zoom"`,
	} {
		if !strings.Contains(chartsJS, zoomToken) {
			t.Fatalf("charts.js missing zoom control token %s", zoomToken)
		}
	}

	for _, panWheelToken := range []string{
		`"wheel"`,
		`"pointerdown"`,
		`"pointermove"`,
		`"pointerup"`,
		`"is-panning"`,
		"setPointerCapture",
	} {
		if !strings.Contains(chartsJS, panWheelToken) {
			t.Fatalf("charts.js missing wheel/pointer-pan token %s", panWheelToken)
		}
	}

	for _, rangeToken := range []string{
		`label: "1 ngày"`,
		`label: "7 ngày"`,
		`label: "1 tháng"`,
		`label: "Tất cả"`,
		"computeRangeRatios",
		"erp-chart-daterange",
		"erp-chart-lightbox",
		`"expand"`,
	} {
		if !strings.Contains(chartsJS, rangeToken) {
			t.Fatalf("charts.js missing time-range filter token %s", rangeToken)
		}
	}

	for _, scrubberToken := range []string{
		`scrubber.type = "range"`,
		`scrubber.className = "erp-chart-scrubber"`,
	} {
		if !strings.Contains(chartsJS, scrubberToken) {
			t.Fatalf("charts.js missing scrubber token %s", scrubberToken)
		}
	}

	for _, statsMarkerToken := range []string{
		`data-stat="min"`,
		`data-stat="avg"`,
		`data-stat="max"`,
		"statMin",
		"statAvg",
		"statMax",
		"setLineDash",
		"theme.avgLine",
		`"toggle-markers"`,
		"state.showMarkers",
		`"is-marker-toggle"`,
		`aria-pressed`,
		"updateInteractiveChrome",
	} {
		if !strings.Contains(chartsJS, statsMarkerToken) {
			t.Fatalf("charts.js missing dynamic Min/Avg/Max or dashed Avg/toggle token %s", statsMarkerToken)
		}
	}

	if !strings.Contains(chartsJS, "ontouchmove") {
		t.Fatal("charts.js missing ontouchmove touch tooltip support")
	}

	lowerChartsJS := strings.ToLower(chartsJS)
	for _, forbidden := range []string{"onclick=", "onchange="} {
		if strings.Contains(lowerChartsJS, forbidden) {
			t.Fatalf("charts.js must not contain inline handler %q", forbidden)
		}
	}

	// 3. charts-interactive.css theme, motion, overflow, and responsive breakpoint contracts
	for _, cssToken := range []string{
		`[data-theme="light"]`,
		"prefers-reduced-motion",
		"min-width: 0",
		"@media (max-width: 520px)",
	} {
		if !strings.Contains(chartsCSS, cssToken) {
			t.Fatalf("charts-interactive.css missing required token %q", cssToken)
		}
	}

	// 4. module-view.js passes onWindowStats updating #standaloneMetricStats dynamically
	for _, modToken := range []string{
		"onWindowStats",
		"updateStandaloneStats",
		`$("standaloneMetricStats")`,
	} {
		if !strings.Contains(moduleViewJS, modToken) {
			t.Fatalf("module-view.js missing required dynamic stats token %q", modToken)
		}
	}

	// 5. Synchronized table & chart date search on both API Module Device and standalone module view
	indexHTML := fetchText("/index.html")
	moduleHTML := fetchText("/module-view.html")
	appJS := fetchText("/js/app.js")
	if !strings.Contains(indexHTML, `id="apiModuleDateSearch"`) {
		t.Fatal("index.html missing #apiModuleDateSearch")
	}
	if !strings.Contains(moduleHTML, `id="standaloneDateSearch"`) {
		t.Fatal("module-view.html missing #standaloneDateSearch")
	}
	for name, body := range map[string]string{
		"app.js":         appJS,
		"module-view.js": moduleViewJS,
		"charts.js":      chartsJS,
	} {
		lower := strings.ToLower(body)
		for _, forbidden := range []string{"onclick=", "onchange="} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s must not contain inline handler %q", name, forbidden)
			}
		}
	}
	for _, tok := range []string{"filterPointsByVnDate", "externalDateFilter"} {
		if !strings.Contains(appJS, tok) {
			t.Fatalf("app.js missing synchronized date search token %q", tok)
		}
		if !strings.Contains(moduleViewJS, tok) {
			t.Fatalf("module-view.js missing synchronized date search token %q", tok)
		}
	}
	if !strings.Contains(chartsJS, "externalDateFilter") {
		t.Fatal("charts.js missing externalDateFilter sync")
	}

	// 6. Time-series buffer & timestamp fidelity guards (never truncate at 48 or stamp wall-clock nowTag)
	if strings.Contains(appJS, "MAX_SERIES_POINTS = 48") {
		t.Fatal("app.js must not cap MAX_SERIES_POINTS at 48")
	}
	if strings.Contains(appJS, "state.seriesHistory[snap.device_id] ? nowTag : baseTime") {
		t.Fatal("app.js must not stamp live snapshot readings with browser wall-clock nowTag")
	}
}
