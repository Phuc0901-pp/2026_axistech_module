package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanbaocorp/axisstream-erp/internal/bridgeclient"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

type apiTestBridge struct{}

func (a *apiTestBridge) FetchProjects(_ context.Context, _ string) ([]domain.Project, error) {
	return []domain.Project{{ID: "p1", Name: "TANBAOCORP_Demo", Organisation: domain.Organisation{SchemaName: "tbncorp"}}}, nil
}
func (a *apiTestBridge) FetchDevices(_ context.Context, _ string, _ string) ([]domain.Device, error) {
	lat, lon := 11.6901, 106.8495
	return []domain.Device{{
		ID: "d1", Name: "Weather", ExternalID: "79DAAFB4", SourceCode: "weather", Active: true,
		Coordinates: &domain.Coordinates{Latitude: lat, Longitude: lon},
	}}, nil
}
func (a *apiTestBridge) FetchTelemetry(_ context.Context, _ string, _ string) ([]domain.DeviceSnapshot, error) {
	return []domain.DeviceSnapshot{{DeviceID: "d1", ExternalID: "79DAAFB4", SourceCode: "weather", Status: "LIVE"}}, nil
}
func (a *apiTestBridge) FetchFields(_ context.Context, _ string, _ string) ([]domain.FieldLocation, error) {
	return []domain.FieldLocation{{ID: "f1", Name: "TRUONG TON FARM"}}, nil
}
func (a *apiTestBridge) FetchAssets(_ context.Context, _ string, _ string) ([]domain.EquipmentAsset, error) {
	return []domain.EquipmentAsset{{ID: "a1", Name: "Nước", AssetType: "Water Tank"}}, nil
}
func (a *apiTestBridge) FetchAlertPolicies(_ context.Context, _ string, _ string) ([]domain.AlertPolicy, error) {
	return []domain.AlertPolicy{{ID: "pol1", ProjectID: "p1", Name: "High Wind", Status: "ACTIVE", Priority: "HIGH"}}, nil
}
func (a *apiTestBridge) FetchAlertHistory(_ context.Context, _ string, _ string) ([]domain.AlertHistoryItem, error) {
	return nil, nil
}
func (a *apiTestBridge) FetchProviders(_ context.Context, _ string, _ string) ([]domain.ProviderConnection, error) {
	return nil, nil
}
func (a *apiTestBridge) FetchWeatherExchange(_ context.Context, _ string, _ string) ([]domain.ExchangeTokenInfo, []domain.WeatherExchangeRow, error) {
	return nil, nil, nil
}
func (a *apiTestBridge) FetchWeatherForecast(_ context.Context, pid string, _ string) (*domain.ProjectForecastBundle, error) {
	lat, lon := 11.6901, 106.8495
	return &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Location: &domain.ForecastLocation{Name: "Long Tân", Latitude: &lat, Longitude: &lon, TimeZone: "Asia/Phnom_Penh"},
			Days:     []domain.ForecastDay{{Date: "2026-11-26"}},
		},
		JanesWeather: domain.WeatherForecastReport{Provider: "Jane's Weather", Status: "DISCONNECTED"},
	}, nil
}
func (a *apiTestBridge) TriggerSync(_ context.Context, _ string) error { return nil }
func (a *apiTestBridge) FetchTelemetryHistory(_ context.Context, _ string, did string, _ int, _ string) ([]domain.TelemetryReading, error) {
	v := 29.4
	if did == "" {
		did = "d1"
	}
	return []domain.TelemetryReading{{DeviceID: did, ExternalID: "79DAAFB4", SourceCode: "weather", Metric: "temperature", Value: &v, Unit: "°C"}}, nil
}
func (a *apiTestBridge) FetchHealthStatus(_ context.Context) (string, string, string, error) {
	return "READY", "demo", "", nil
}
func (a *apiTestBridge) CheckHealth(_ context.Context) (string, error) { return "READY", nil }
func (a *apiTestBridge) SubscribeStream(_ context.Context, _ func(bridgeclient.BridgeSSEEvent)) error {
	return nil
}

func setupTestRouter(t *testing.T) (http.Handler, *repository.Store) {
	t.Helper()
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "test-init"); err != nil {
		t.Fatal(err)
	}
	return NewRouter(NewHandler(svc, store, hub, log), log), store
}

func TestGUT023_ERPQueryEndpoints(t *testing.T) {
	router, _ := setupTestRouter(t)
	for _, ep := range []string{
		"/api/erp/v1/dashboard",
		"/api/erp/v1/projects",
		"/api/erp/v1/devices",
		"/api/erp/v1/telemetry",
		"/api/erp/v1/fields",
		"/api/erp/v1/assets",
		"/api/erp/v1/alerts/policies",
		"/api/erp/v1/exchange/weather",
		"/api/erp/v1/audit",
	} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", ep, rec.Code)
		}
	}
}

func TestGUT024_IncidentWorkflowAPIAndAuditTrail(t *testing.T) {
	router, store := setupTestRouter(t)
	beforeAudit := len(store.ListAudit(100))

	reqAck := httptest.NewRequest(http.MethodPost, "/api/erp/v1/incidents/inc-pol1/acknowledge", bytes.NewBufferString(`{"actor":"admin","notes":"on it"}`))
	recAck := httptest.NewRecorder()
	router.ServeHTTP(recAck, reqAck)
	if recAck.Code != http.StatusOK {
		t.Fatalf("ack expected 200, got %d: %s", recAck.Code, recAck.Body.String())
	}

	reqRes := httptest.NewRequest(http.MethodPost, "/api/erp/v1/incidents/inc-pol1/resolve", bytes.NewBufferString(`{"actor":"admin","notes":"done"}`))
	recRes := httptest.NewRecorder()
	router.ServeHTTP(recRes, reqRes)
	if recRes.Code != http.StatusOK {
		t.Fatalf("resolve expected 200, got %d", recRes.Code)
	}

	if len(store.ListAudit(100)) != beforeAudit+2 {
		t.Fatal("expected 2 audit entries recorded for ack+resolve")
	}
}

func TestGUT025_ISO27001SecurityHeadersEnforced(t *testing.T) {
	router, _ := setupTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	req.Header.Set("X-Correlation-ID", "cid-sec-check")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Header().Get("X-Frame-Options") != "DENY" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("X-Correlation-ID") != "cid-sec-check" {
		t.Fatalf("missing security headers: %+v", rec.Header())
	}
}

func TestGUT026_RFC9457ErrorOnInvalidIncidentTransition(t *testing.T) {
	router, _ := setupTestRouter(t)
	req := httptest.NewRequest(http.MethodPost, "/api/erp/v1/incidents/nonexistent/acknowledge", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("expected application/problem+json, got %q", rec.Header().Get("Content-Type"))
	}
	var prob map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &prob)
	if prob["title"] != "INCIDENT_NOT_FOUND" {
		t.Fatalf("unexpected problem title: %+v", prob)
	}
}

func TestGUT027_EmbeddedISODashboardStaticAssets(t *testing.T) {
	router, _ := setupTestRouter(t)
	for _, path := range []string{"/", "/css/app.css", "/js/app.js"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("static %s expected 200 non-empty, got %d", path, rec.Code)
		}
	}
}

func TestGUT028_HealthLiveAndReadyProbes(t *testing.T) {
	router, store := setupTestRouter(t)
	recLive := httptest.NewRecorder()
	router.ServeHTTP(recLive, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if recLive.Code != http.StatusOK {
		t.Fatalf("/health/live expected 200, got %d", recLive.Code)
	}

	recReady := httptest.NewRecorder()
	router.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recReady.Code != http.StatusOK {
		t.Fatalf("/health/ready expected 200, got %d", recReady.Code)
	}

	store.SetSyncStatus(domain.SyncStatus{BridgeHealth: "DOWN"})
	recDown := httptest.NewRecorder()
	router.ServeHTTP(recDown, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if recDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("/health/ready expected 503 when bridge DOWN, got %d", recDown.Code)
	}
}

func TestGUT032_ForecastEndpointAndEmbeddedUITab(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/forecast?project_id=p1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/erp/v1/forecast expected 200, got %d", rec.Code)
	}
	var bundle domain.ProjectForecastBundle
	if err := json.Unmarshal(rec.Body.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.MetNorway.Status != "CONNECTED" || bundle.JanesWeather.Status != "DISCONNECTED" {
		t.Fatalf("unexpected forecast bundle: %+v", bundle)
	}

	uiRec := httptest.NewRecorder()
	router.ServeHTTP(uiRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(uiRec.Body.String(), "tab-forecast") {
		t.Fatal("embedded index.html missing Weather Forecast tab")
	}
}

func TestGUT033_CSPAllowsGoogleSatelliteTilesAndLocksScripts(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	for _, required := range []string{
		"script-src 'self'",
		"https://mt0.google.com",
		"https://mt3.google.com",
	} {
		if !strings.Contains(csp, required) {
			t.Fatalf("CSP missing %q: %s", required, csp)
		}
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing X-Frame-Options DENY")
	}
}

func TestGUT034_EmbeddedModularFrontendAndVendorAssets(t *testing.T) {
	router, _ := setupTestRouter(t)
	assets := []string{
		"/",
		"/css/tokens.css",
		"/css/app.css",
		"/vendor/leaflet.min.css",
		"/vendor/leaflet.min.js",
		"/vendor/lucide.min.js",
		"/js/icons.js",
		"/js/map-engine.js",
		"/js/charts.js",
		"/js/inspector.js",
		"/js/app.js",
	}
	for _, p := range assets {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("embedded asset %s failed: status=%d len=%d", p, rec.Code, rec.Body.Len())
		}
	}
	for _, blocked := range []string{"/js/chibi-icons.js", "/init.js", "/js/init.js"} {
		removed := httptest.NewRecorder()
		router.ServeHTTP(removed, httptest.NewRequest(http.MethodGet, blocked, nil))
		if removed.Code != http.StatusNotFound {
			t.Fatalf("%s must return 404, got %d", blocked, removed.Code)
		}
	}
}

func TestGUT035_SatelliteMapDataEndpointsReturnGeoJSONAndCoords(t *testing.T) {
	router, _ := setupTestRouter(t)
	recDash := httptest.NewRecorder()
	router.ServeHTTP(recDash, httptest.NewRequest(http.MethodGet, "/api/erp/v1/dashboard?project_id=p1", nil))
	if recDash.Code != http.StatusOK || !strings.Contains(recDash.Body.String(), "79DAAFB4") {
		t.Fatalf("dashboard missing device payload: %s", recDash.Body.String())
	}

	recFields := httptest.NewRecorder()
	router.ServeHTTP(recFields, httptest.NewRequest(http.MethodGet, "/api/erp/v1/fields?project_id=p1", nil))
	if recFields.Code != http.StatusOK || !strings.Contains(recFields.Body.String(), "TRUONG TON FARM") {
		t.Fatalf("fields missing farm location payload: %s", recFields.Body.String())
	}
}

func TestGUT036_DeviceInspectorTelemetryAndAlertHistoryEndpoints(t *testing.T) {
	router, _ := setupTestRouter(t)
	recTel := httptest.NewRecorder()
	router.ServeHTTP(recTel, httptest.NewRequest(http.MethodGet, "/api/erp/v1/telemetry?project_id=p1&device_id=d1", nil))
	if recTel.Code != http.StatusOK {
		t.Fatalf("telemetry query failed: %d", recTel.Code)
	}

	recHist := httptest.NewRecorder()
	router.ServeHTTP(recHist, httptest.NewRequest(http.MethodGet, "/api/erp/v1/alerts/history?project_id=p1", nil))
	if recHist.Code != http.StatusOK {
		t.Fatalf("alert history query failed: %d", recHist.Code)
	}
}

func TestGUT037_IndexHTMLWiresSatelliteDrawerSearchAndPureLucide(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	html := rec.Body.String()
	for _, token := range []string{
		`id="overviewMap"`,
		`id="fullMap"`,
		`id="deviceDrawer"`,
		`id="searchModal"`,
		`id="vendorGrid"`,
		`id="productList"`,
		`id="productDetailPanel"`,
		`id="productRealtimeCanvas"`,
		`/vendor/leaflet.min.js`,
		`/vendor/lucide.min.js`,
		`/js/icons.js`,
		`/js/map-engine.js`,
	} {
		if !strings.Contains(html, token) {
			t.Fatalf("index.html missing %s", token)
		}
	}
	if strings.Contains(strings.ToLower(html), "chibi") {
		t.Fatal("index.html must not contain legacy chibi icon references")
	}
}

func TestGUT040_EncryptedStorePersistenceAndSecurityStatusAPI(t *testing.T) {
	tmpFile := t.TempDir() + "/encrypted_erp_state.json"
	store, err := repository.NewEncryptedStore(tmpFile, "test-iso27001-erp-key")
	if err != nil {
		t.Fatalf("NewEncryptedStore failed: %v", err)
	}
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "cid-enc-1"); err != nil {
		t.Fatalf("SyncOnce failed: %v", err)
	}

	reloaded, err := repository.NewEncryptedStore(tmpFile, "test-iso27001-erp-key")
	if err != nil {
		t.Fatalf("reload encrypted store failed: %v", err)
	}
	if !reloaded.EncryptionEnabled() || !reloaded.VerifyAuditChain() || reloaded.AuditCount() == 0 {
		t.Fatalf("unexpected encrypted store state: enc=%v chain=%v audits=%d",
			reloaded.EncryptionEnabled(), reloaded.VerifyAuditChain(), reloaded.AuditCount())
	}

	router := NewRouter(NewHandler(service.NewERPService(reloaded, &apiTestBridge{}, hub, log), reloaded, hub, log), log)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on security status, got %d: %s", rec.Code, rec.Body.String())
	}
	var posture domain.SecurityPosture
	if err := json.Unmarshal(rec.Body.Bytes(), &posture); err != nil {
		t.Fatalf("invalid security status JSON: %v", err)
	}
	if !posture.EncryptionAtRest || posture.EncryptionAlgorithm != "AES-256-GCM" || !posture.AuditChainVerified || posture.AuditEntries == 0 {
		t.Fatalf("unexpected security posture: %+v", posture)
	}
	if rec.Header().Get("Strict-Transport-Security") == "" || rec.Header().Get("Permissions-Policy") == "" {
		t.Fatalf("missing HSTS or Permissions-Policy security header")
	}
}

func TestGUT041_PureLucideAxisTechEnterpriseERPWorkflow(t *testing.T) {
	router, _ := setupTestRouter(t)
	legacy1 := "xiao" + "ma"
	legacy2 := "multi_" + "vendor"
	checked := []string{"/", "/js/icons.js", "/js/map-engine.js", "/js/inspector.js", "/js/app.js", "/js/charts.js", "/css/tokens.css", "/css/app.css"}
	for _, path := range checked {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("failed fetching %s: %d", path, rec.Code)
		}
		lower := strings.ToLower(rec.Body.String())
		if strings.Contains(lower, "chibi") || strings.Contains(lower, legacy1) || strings.Contains(lower, legacy2) {
			t.Fatalf("static asset %s contains removed legacy vendor or chibi reference", path)
		}
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	appJs := appRec.Body.String()
	for _, sym := range []string{
		"renderCascadingWorkflow",
		"renderCascadingStep3",
		"getActiveWorkspaceContext",
		"renderAudit",
		"powerBadge",
		"PAGE_SIZE = 5",
		"weatherSymbolBadgeHtml",
		"ERPIcons",
	} {
		if !strings.Contains(appJs, sym) {
			t.Fatalf("app.js missing ERP workflow symbol %q", sym)
		}
	}
}

func TestGUT042_RealtimeChartsEngineAndFavicon(t *testing.T) {
	router, _ := setupTestRouter(t)
	chartRec := httptest.NewRecorder()
	router.ServeHTTP(chartRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	chartJS := chartRec.Body.String()
	if chartRec.Code != http.StatusOK || !strings.Contains(chartJS, "renderRealtimeSeries") || !strings.Contains(chartJS, "renderComponentChartsGrid") {
		t.Fatalf("charts.js missing renderRealtimeSeries or renderComponentChartsGrid export")
	}
	if !strings.Contains(chartJS, "setupCanvas(canvas") || strings.Contains(chartJS, "fitHiDpi") {
		t.Fatalf("charts.js must use setupCanvas(canvas) and never call undefined fitHiDpi")
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if !strings.Contains(appRec.Body.String(), "buildComponentChartSpecs") {
		t.Fatal("app.js missing buildComponentChartSpecs")
	}

	favRec := httptest.NewRecorder()
	router.ServeHTTP(favRec, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	if favRec.Code != http.StatusOK || favRec.Body.Len() == 0 {
		t.Fatalf("favicon.svg missing: status=%d", favRec.Code)
	}

	htmlRec := httptest.NewRecorder()
	router.ServeHTTP(htmlRec, httptest.NewRequest(http.MethodGet, "/", nil))
	html := htmlRec.Body.String()
	if strings.Contains(html, `id="tab-exchange"`) || strings.Contains(html, `data-tab="exchange"`) {
		t.Fatal("index.html must not contain removed Weather Exchange tab")
	}
	for _, canvasID := range []string{
		`data-tab="api-module"`,
		`id="tab-api-module"`,
		`id="apiModuleMap"`,
		`id="apiModuleChartCanvas"`,
		`id="apiModuleTableBody"`,
		`id="apiModulePagination"`,
		`id="productRealtimeCanvas"`,
		`id="trendCanvas"`,
		`id="forecastCanvas"`,
		`id="componentChartsGrid"`,
		`id="forecastComponentCharts"`,
		`id="forecastSymbolStrip"`,
		`id="alertHistoryPagination"`,
		`id="auditPagination"`,
		`id="telemetryComponentCharts"`,
		`id="securityPostureGrid"`,
		`id="securityOverallBadge"`,
	} {
		if !strings.Contains(html, canvasID) {
			t.Fatalf("index.html missing ERP element %s", canvasID)
		}
	}
}

func TestGUT046_ApiModuleDeviceModesAnd10RowPagination(t *testing.T) {
	router, _ := setupTestRouter(t)
	htmlRec := httptest.NewRecorder()
	router.ServeHTTP(htmlRec, httptest.NewRequest(http.MethodGet, "/", nil))
	html := htmlRec.Body.String()
	for _, tok := range []string{`data-api-mode="devices"`, `data-api-mode="forecast"`, `id="apiModuleDeviceSelect"`} {
		if !strings.Contains(html, tok) {
			t.Fatalf("index.html missing API Module Device control %s", tok)
		}
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	appJs := appRec.Body.String()
	for _, sym := range []string{"API_MODULE_PAGE_SIZE = 5", "renderApiModuleDevice", "API_FORECAST_METRICS"} {
		if !strings.Contains(appJs, sym) {
			t.Fatalf("app.js missing API Module Device symbol %q", sym)
		}
	}
}

func TestGUT047_ForecastLocationMapAndWGS84Guard(t *testing.T) {
	router, _ := setupTestRouter(t)
	mapRec := httptest.NewRecorder()
	router.ServeHTTP(mapRec, httptest.NewRequest(http.MethodGet, "/js/map-engine.js", nil))
	mapJs := mapRec.Body.String()
	for _, sym := range []string{"forecastGroup", "renderForecastLocation", "lat >= -90 && lat <= 90"} {
		if !strings.Contains(mapJs, sym) {
			t.Fatalf("map-engine.js missing forecast geolocation symbol %q", sym)
		}
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if !strings.Contains(appRec.Body.String(), "resolveForecastLocation") {
		t.Fatal("app.js missing resolveForecastLocation helper")
	}
}

func TestGUT048_ForecastLocationAndDeviceCoordsAPI(t *testing.T) {
	router, _ := setupTestRouter(t)
	fcRec := httptest.NewRecorder()
	router.ServeHTTP(fcRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/forecast?project_id=p1", nil))
	if fcRec.Code != http.StatusOK || !strings.Contains(fcRec.Body.String(), "11.6901") || !strings.Contains(fcRec.Body.String(), "106.8495") {
		t.Fatalf("forecast response missing target location coordinates: %s", fcRec.Body.String())
	}

	devRec := httptest.NewRecorder()
	router.ServeHTTP(devRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/devices?project_id=p1", nil))
	if devRec.Code != http.StatusOK || !strings.Contains(devRec.Body.String(), "11.6901") {
		t.Fatalf("devices response missing coordinates: %s", devRec.Body.String())
	}
}

func TestGUT050_TbsgAgTechPortableModuleAPIsAndInvalidToken400(t *testing.T) {
	router, _ := setupTestRouter(t)

	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
	if catRec.Code != http.StatusOK {
		t.Fatalf("modules catalog failed: %d %s", catRec.Code, catRec.Body.String())
	}
	var cat struct {
		Namespace string `json:"namespace"`
		Devices   []struct {
			Token  string `json:"token"`
			UIURL  string `json:"ui_url"`
			APIURL string `json:"api_url"`
		} `json:"devices"`
		Forecasts []struct {
			Token  string `json:"token"`
			UIURL  string `json:"ui_url"`
			APIURL string `json:"api_url"`
		} `json:"forecasts"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || cat.Namespace != "tbsgagtech" || len(cat.Devices) == 0 || len(cat.Forecasts) == 0 {
		t.Fatalf("unexpected catalog payload: %s (%v)", catRec.Body.String(), err)
	}
	if !strings.HasPrefix(cat.Devices[0].Token, "dev_") || !strings.HasPrefix(cat.Forecasts[0].Token, "fcp_") {
		t.Fatalf("expected opaque dev_/fcp_ tokens, got %+v", cat)
	}

	devRec := httptest.NewRecorder()
	router.ServeHTTP(devRec, httptest.NewRequest(http.MethodGet, cat.Devices[0].APIURL+"?page=1&page_size=10", nil))
	if devRec.Code != http.StatusOK || !strings.Contains(devRec.Body.String(), `"power_state"`) || !strings.Contains(devRec.Body.String(), `"page_size":10`) {
		t.Fatalf("portable device module API failed: %d %s", devRec.Code, devRec.Body.String())
	}

	fcRec := httptest.NewRecorder()
	router.ServeHTTP(fcRec, httptest.NewRequest(http.MethodGet, cat.Forecasts[0].APIURL+"?metric=temperature&page=1&page_size=10", nil))
	if fcRec.Code != http.StatusOK || !strings.Contains(fcRec.Body.String(), "11.6901") || !strings.Contains(fcRec.Body.String(), `"location"`) {
		t.Fatalf("portable forecast module API failed: %d %s", fcRec.Code, fcRec.Body.String())
	}

	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_tampered_token", nil))
	if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "INVALID_RESOURCE_TOKEN") {
		t.Fatalf("expected RFC 9457 400 on tampered token, got %d %s", badRec.Code, badRec.Body.String())
	}
}

func TestGUT051_TbsgAgTechISODeepLinkSPARouting(t *testing.T) {
	router, _ := setupTestRouter(t)
	for _, path := range []string{
		"/tbsgagtech/v1/overview",
		"/tbsgagtech/v1/compliance/audit",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="tab-api-module"`) {
			t.Fatalf("expected full ERP SPA HTML 200 for deep-link %s, got %d", path, rec.Code)
		}
	}
	for _, path := range []string{
		"/tbsgagtech/v1/modules/devices/dev_demo",
		"/tbsgagtech/v1/modules/forecast/fcp_demo",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="standaloneMap"`) {
			t.Fatalf("expected isolated module-view HTML 200 for %s, got %d", path, rec.Code)
		}
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	appJs := appRec.Body.String()
	for _, sym := range []string{"/tbsgagtech/v1/overview", "applyRouteFromLocation", "syncBrowserUrl", "resolveCurrentModuleShare"} {
		if !strings.Contains(appJs, sym) {
			t.Fatalf("app.js missing tbsgagtech ISO SPA route symbol %q", sym)
		}
	}
}

func TestGUT052_StandaloneISOPageStripsAllERPChrome(t *testing.T) {
	router, _ := setupTestRouter(t)
	for _, path := range []string{
		"/tbsgagtech/v1/modules/devices/dev_sample_token",
		"/tbsgagtech/v1/modules/forecast/fcp_sample_token",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for standalone module page %s, got %d", path, rec.Code)
		}
		html := rec.Body.String()
		for _, forbidden := range []string{`class="sidebar"`, `id="projectSelect"`, `id="quickSearchBtn"`, `Security &amp; Audit Trail`, `id="apiModuleDeviceSelect"`} {
			if strings.Contains(html, forbidden) {
				t.Fatalf("standalone page %s must strip ERP chrome element %s", path, forbidden)
			}
		}
		for _, required := range []string{`id="standaloneMap"`, `id="standaloneTableBody"`, `id="standaloneChartCanvas"`, `id="standaloneLiveBadge"`, `/js/module-view.js`} {
			if !strings.Contains(html, required) {
				t.Fatalf("standalone page %s missing core module element %s", path, required)
			}
		}
	}
}

func TestGUT053_StandaloneModuleJSLeastPrivilegeAndAutoSync(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("failed loading /js/module-view.js: %d", rec.Code)
	}
	js := rec.Body.String()
	for _, required := range []string{`/api/tbsgagtech/v1/modules/`, `EventSource("/api/erp/v1/events")`, `setInterval`, `PAGE_SIZE = 5`, `sync_update`} {
		if !strings.Contains(js, required) {
			t.Fatalf("module-view.js missing required isolated auto-sync contract %q", required)
		}
	}
	for _, forbidden := range []string{`/api/erp/v1/projects`, `/api/erp/v1/audit`, `/api/erp/v1/dashboard`, `/api/erp/v1/incidents`} {
		if strings.Contains(js, forbidden) {
			t.Fatalf("module-view.js violates least privilege by referencing %q", forbidden)
		}
	}
}

func TestGUT054_PortableDeviceModuleAvailableMetricsAndFilter(t *testing.T) {
	router, _ := setupTestRouter(t)
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
	var cat struct {
		Devices []struct {
			APIURL string `json:"api_url"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
		t.Fatalf("catalog missing devices: %s", catRec.Body.String())
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, cat.Devices[0].APIURL+"?metric=temperature&page=1&page_size=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("device module query failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, tok := range []string{`"available_metrics":["temperature"]`, `"power_state"`, `"geolocation"`, `"page_size":10`, `"metric":"temperature"`} {
		if !strings.Contains(body, tok) {
			t.Fatalf("device module response missing %s: %s", tok, body)
		}
	}
}

func TestGUT055_StandaloneIsolationAndAdminRoutesIntact(t *testing.T) {
	router, _ := setupTestRouter(t)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/fcp_corrupted_sig", nil))
	if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "INVALID_RESOURCE_TOKEN") {
		t.Fatalf("expected 400 INVALID_RESOURCE_TOKEN on forged forecast token, got %d %s", badRec.Code, badRec.Body.String())
	}

	adminRec := httptest.NewRecorder()
	router.ServeHTTP(adminRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/compliance/audit", nil))
	if adminRec.Code != http.StatusOK || !strings.Contains(adminRec.Body.String(), `id="auditBody"`) {
		t.Fatalf("admin audit route broken: %d", adminRec.Code)
	}
}

func TestGUT056_VietnameseMetricLocalizationAndTooltips(t *testing.T) {
	router, _ := setupTestRouter(t)

	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	if iconsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for icons.js, got %d", iconsRec.Code)
	}
	iconsBody := iconsRec.Body.String()
	requiredDictTokens := []string{
		"getMetricMeta",
		"Nhiệt độ không khí",
		"Nhiệt độ môi trường không khí",
		"Áp suất khí quyển",
		"Áp suất khí quyển tại trạm",
		"Áp suất mực nước biển",
		"Độ ẩm tương đối",
		"Chỉ số Delta-T (Bốc hơi)",
		"Điểm sương",
		"Tốc độ gió TB",
		"Gió giật",
		"Hướng gió",
		"Bức xạ mặt trời",
		"Chỉ số UV",
		"Lượng mưa tích lũy",
		"Lượng mưa 24 giờ qua",
		"Mức pin",
		"Cường độ tín hiệu (RSSI)",
	}
	for _, tok := range requiredDictTokens {
		if !strings.Contains(iconsBody, tok) {
			t.Fatalf("icons.js missing standardized Vietnamese metric/tooltip %q", tok)
		}
	}

	for _, jsPath := range []string{"/js/module-view.js", "/js/app.js", "/js/inspector.js"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, jsPath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", jsPath, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "getMetricMeta") {
			t.Fatalf("%s must use window.ERPIcons.getMetricMeta for standardized metric labels & tooltips", jsPath)
		}
	}

	modJsRec := httptest.NewRecorder()
	router.ServeHTTP(modJsRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	for _, fcTok := range []string{"Nhiệt độ cảm nhận", "Lượng mưa (1 giờ)", "Độ che phủ mây"} {
		if !strings.Contains(modJsRec.Body.String(), fcTok) {
			t.Fatalf("module-view.js missing Vietnamese forecast metric label %q", fcTok)
		}
	}
}

func TestGUT057_CollapsibleSidebarU417NavigationAndA11y(t *testing.T) {
	router, _ := setupTestRouter(t)

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/sidebar-u417.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/sidebar-u417.css, got %d", cssRec.Code)
	}
	cssBody := cssRec.Body.String()
	for _, tok := range []string{
		"Lucian UX/UI Prompt #417 · MIT License (c) 2026 Seokwoooo",
		".u417",
		".u417-sb",
		".u417-pl",
		".u417-tg",
		`[data-theme="light"] .u417`,
		"prefers-reduced-motion: reduce",
	} {
		if !strings.Contains(cssBody, tok) {
			t.Fatalf("sidebar-u417.css missing expected token %q", tok)
		}
	}

	jsRec := httptest.NewRecorder()
	router.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/js/sidebar-u417.js", nil))
	if jsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/sidebar-u417.js, got %d", jsRec.Code)
	}
	jsBody := jsRec.Body.String()
	for _, tok := range []string{
		"Lucian UX/UI Prompt #417 · MIT License (c) 2026 Seokwoooo",
		"U417Sidebar",
		"aria-expanded",
		"aria-current",
		"ArrowDown",
		"ArrowUp",
	} {
		if !strings.Contains(jsBody, tok) {
			t.Fatalf("sidebar-u417.js missing expected token %q", tok)
		}
	}

	htmlRec := httptest.NewRecorder()
	router.ServeHTTP(htmlRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if htmlRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", htmlRec.Code)
	}
	htmlBody := htmlRec.Body.String()
	for _, tok := range []string{
		"/css/sidebar-u417.css",
		"/js/sidebar-u417.js",
		`class="ux u417"`,
		`class="u417-sb"`,
		`class="u417-pl"`,
		`class="u417-tg"`,
		`id="u417IncidentBadge"`,
		`data-tab="overview"`,
		`data-tab="telemetry"`,
		`data-tab="forecast"`,
		`data-tab="fields"`,
		`data-tab="assets"`,
		`data-tab="api-module"`,
		`data-tab="incidents"`,
		`data-tab="audit"`,
	} {
		if !strings.Contains(htmlBody, tok) {
			t.Fatalf("index.html missing collapsible sidebar wiring %q", tok)
		}
	}
	for _, sampleCopy := range []string{"Haru", ">Inbox<", ">Calendar<"} {
		if strings.Contains(htmlBody, sampleCopy) {
			t.Fatalf("index.html leaked sample copy %q from demo snippet", sampleCopy)
		}
	}
}

func TestGUT058_ResponsiveMobileTabletBreakpointsAndTouchSupport(t *testing.T) {
	router, _ := setupTestRouter(t)

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	indexHTML := indexRec.Body.String()
	for _, tok := range []string{"viewport-fit=cover", `id="mobileMenuBtn"`, `id="u417Backdrop"`} {
		if !strings.Contains(indexHTML, tok) {
			t.Fatalf("index.html missing responsive drawer token %q", tok)
		}
	}

	modRec := httptest.NewRecorder()
	router.ServeHTTP(modRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_any", nil))
	if modRec.Code != http.StatusOK || !strings.Contains(modRec.Body.String(), "viewport-fit=cover") || !strings.Contains(modRec.Body.String(), "standalone-chart") {
		t.Fatalf("module-view.html missing responsive viewport/chart class: %d", modRec.Code)
	}

	appCSSRec := httptest.NewRecorder()
	router.ServeHTTP(appCSSRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	appCSS := appCSSRec.Body.String()
	for _, tok := range []string{"@media (max-width: 1024px)", "@media (max-width: 768px)", "@media (max-width: 480px)", "minmax(min(100%,"} {
		if !strings.Contains(appCSS, tok) {
			t.Fatalf("app.css missing responsive rule %q", tok)
		}
	}

	sbCSSRec := httptest.NewRecorder()
	router.ServeHTTP(sbCSSRec, httptest.NewRequest(http.MethodGet, "/css/sidebar-u417.css", nil))
	if !strings.Contains(sbCSSRec.Body.String(), ".is-mobile-open") || !strings.Contains(sbCSSRec.Body.String(), ".u417-backdrop") {
		t.Fatal("sidebar-u417.css missing mobile drawer classes")
	}

	sbJSRec := httptest.NewRecorder()
	router.ServeHTTP(sbJSRec, httptest.NewRequest(http.MethodGet, "/js/sidebar-u417.js", nil))
	if !strings.Contains(sbJSRec.Body.String(), "openMobileDrawer") {
		t.Fatal("sidebar-u417.js missing openMobileDrawer handler")
	}

	chartsJSRec := httptest.NewRecorder()
	router.ServeHTTP(chartsJSRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	if !strings.Contains(chartsJSRec.Body.String(), "ontouchmove") {
		t.Fatal("charts.js missing touch tooltip support")
	}

	for _, jsPath := range []string{"/js/app.js", "/js/module-view.js"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, jsPath, nil))
		if !strings.Contains(rec.Body.String(), "orientationchange") {
			t.Fatalf("%s missing orientationchange responsive reflow handler", jsPath)
		}
	}
}

func TestGUT060_PostgresComposeIsolationAndMigrationContract(t *testing.T) {
	repoRoot := filepath.Join("..", "..", "..", "..")
	for _, composeName := range []string{"docker-compose.synology.yml", "docker-compose.prod.yml"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, composeName))
		if err != nil {
			t.Fatalf("missing %s: %v", composeName, err)
		}
		txt := string(raw)
		if !strings.Contains(txt, "postgres:16-alpine") || !strings.Contains(txt, "POSTGRES_HOST:") {
			t.Fatalf("%s missing postgres:16-alpine or POSTGRES_HOST wiring", composeName)
		}
		if strings.Contains(txt, "5432:5432") {
			t.Fatalf("%s must NOT expose Postgres port 5432 on host network", composeName)
		}
		if strings.Contains(txt, "POSTGRES_PASSWORD:") || strings.Contains(txt, "POSTGRES_DB: ${") {
			t.Fatalf("%s must NOT override .env.prod Postgres variables via environment interpolation", composeName)
		}
	}
	sql003, err := os.ReadFile(filepath.Join(repoRoot, "db", "migrations", "003_security_rls_and_audit_immutability.sql"))
	if err != nil {
		t.Fatalf("missing 003_security_rls_and_audit_immutability.sql: %v", err)
	}
	if !strings.Contains(string(sql003), "trg_compliance_audit_immutable") {
		t.Fatal("003_security_rls_and_audit_immutability.sql missing audit immutability trigger")
	}
}

func TestGUT061_AuthLoginLogoutSessionAndPBKDF2(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	h := NewHandler(svc, store, hub, log)
	am := h.auth
	if err := am.RegisterUser("operator@tanbaocorp.vn", "Test Operator", "OPERATOR", "OpTestPass!2026"); err != nil {
		t.Fatalf("RegisterUser failed: %v", err)
	}
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "internal-api-key",
	})

	badBody := strings.NewReader(`{"email":"operator@tanbaocorp.vn","password":"wrong"}`)
	badRec := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", badBody)
	badReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized || !strings.Contains(badRec.Body.String(), `"tries_left":2`) {
		t.Fatalf("expected 401 with tries_left=2, got %d %s", badRec.Code, badRec.Body.String())
	}

	okBody := strings.NewReader(`{"email":"operator@tanbaocorp.vn","password":"OpTestPass!2026"}`)
	okRec := httptest.NewRecorder()
	okReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", okBody)
	okReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), `"ok":true`) {
		t.Fatalf("expected 200 login ok, got %d %s", okRec.Code, okRec.Body.String())
	}
	cookies := okRec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "axistech_session" {
		t.Fatalf("expected axistech_session cookie, got %+v", cookies)
	}

	meRec := httptest.NewRecorder()
	meReq := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	meReq.AddCookie(cookies[0])
	router.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK || !strings.Contains(meRec.Body.String(), `"authenticated":true`) {
		t.Fatalf("expected authenticated:true on /api/auth/me, got %d %s", meRec.Code, meRec.Body.String())
	}

	outRec := httptest.NewRecorder()
	router.ServeHTTP(outRec, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if outRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/logout, got %d", outRec.Code)
	}
}

func TestGUT062_ModuleAxistechBrandingLogoLoginU062AndMobileFocus(t *testing.T) {
	router, _ := setupTestRouter(t)

	logoRec := httptest.NewRecorder()
	router.ServeHTTP(logoRec, httptest.NewRequest(http.MethodGet, "/img/logo.png", nil))
	if logoRec.Code != http.StatusOK || logoRec.Body.Len() < 100 || !bytes.HasPrefix(logoRec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("expected valid PNG /img/logo.png, got status=%d len=%d", logoRec.Code, logoRec.Body.Len())
	}

	for _, loginRoute := range []string{"/login", "/tbsgagtech/v1/login"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, loginRoute, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on %s, got %d", loginRoute, rec.Code)
		}
		html := rec.Body.String()
		for _, tok := range []string{"Module Axistech", "/img/logo.png", "u062", "login-u062.css", "login-u062.js", "admin@tanbaocorp.vn"} {
			if !strings.Contains(html, tok) {
				t.Fatalf("%s missing token %q", loginRoute, tok)
			}
		}
		for _, sample := range []string{"Lumen", "Seoyeon", "lumen2026"} {
			if strings.Contains(html, sample) {
				t.Fatalf("%s leaked sample string %q", loginRoute, sample)
			}
		}
	}

	idxRec := httptest.NewRecorder()
	router.ServeHTTP(idxRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(idxRec.Body.String(), "Module Axistech") || !strings.Contains(idxRec.Body.String(), `id="logoutBtn"`) {
		t.Fatal("index.html missing Module Axistech brand or logoutBtn")
	}

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if !strings.Contains(cssRec.Body.String(), "overflow-x: clip") {
		t.Fatal("app.css must use overflow-x: clip so sticky sidebar stays pinned")
	}

	chartsRec := httptest.NewRecorder()
	router.ServeHTTP(chartsRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	if !strings.Contains(chartsRec.Body.String(), "focus-chart-bar") {
		t.Fatal("charts.js missing mobile/tablet Focus Chart mode")
	}
}

func TestGUT045_RateLimiterAndRequireAPIKeyMutationGuard(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	router := NewRouterWithOptions(NewHandler(svc, store, hub, log), log, RouterSecurityOptions{
		RateLimitRPM:  3,
		RequireAPIKey: true,
		APIKey:        "erp-mutation-secret",
	})

	reqNoKey := httptest.NewRequest(http.MethodPost, "/api/erp/v1/sync/now", nil)
	reqNoKey.RemoteAddr = "198.51.100.10:12345"
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, reqNoKey)
	if rec1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without API key, got %d", rec1.Code)
	}

	reqWithKey := httptest.NewRequest(http.MethodPost, "/api/erp/v1/sync/now", nil)
	reqWithKey.RemoteAddr = "198.51.100.10:12345"
	reqWithKey.Header.Set("X-API-Key", "erp-mutation-secret")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, reqWithKey)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid X-API-Key, got %d: %s", rec2.Code, rec2.Body.String())
	}

	reqGetNoKey := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqGetNoKey.RemoteAddr = "198.51.100.10:12345"
	recGetNoKey := httptest.NewRecorder()
	router.ServeHTTP(recGetNoKey, reqGetNoKey)
	if recGetNoKey.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated ERP GET with RequireAPIKey, got %d", recGetNoKey.Code)
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqGet.RemoteAddr = "198.51.100.10:12345"
	reqGet.Header.Set("X-API-Key", "erp-mutation-secret")
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, reqGet)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for 2nd keyed request within RPM limit, got %d", rec3.Code)
	}

	reqGet3 := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqGet3.RemoteAddr = "198.51.100.10:12345"
	reqGet3.Header.Set("X-API-Key", "erp-mutation-secret")
	rec3b := httptest.NewRecorder()
	router.ServeHTTP(rec3b, reqGet3)
	if rec3b.Code != http.StatusOK {
		t.Fatalf("expected 200 for 3rd keyed request within RPM limit, got %d", rec3b.Code)
	}

	reqLimited := httptest.NewRequest(http.MethodGet, "/api/erp/v1/security/status", nil)
	reqLimited.RemoteAddr = "198.51.100.10:12345"
	reqLimited.Header.Set("X-API-Key", "erp-mutation-secret")
	rec4 := httptest.NewRecorder()
	router.ServeHTTP(rec4, reqLimited)
	if rec4.Code != http.StatusTooManyRequests || rec4.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 rate limit on 4th keyed request, got %d", rec4.Code)
	}
}

func TestGUT044_TelemetryHistoryEndpointAndHydrationWiring(t *testing.T) {
	router, _ := setupTestRouter(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/telemetry/history?project_id=p1&device_id=d1&hours=24", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on telemetry history endpoint, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"temperature"`) {
		t.Fatalf("expected temperature history reading fallback in response, got %s", rec.Body.String())
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if !strings.Contains(appRec.Body.String(), "/api/erp/v1/telemetry/history") || !strings.Contains(appRec.Body.String(), "ingestHistoryReadings") {
		t.Fatal("app.js missing telemetry history hydration wiring")
	}
}

func TestGUT063_UIGuardRightClickAndDevToolsShortcutLock(t *testing.T) {
	router, _ := setupTestRouter(t)

	guardRec := httptest.NewRecorder()
	router.ServeHTTP(guardRec, httptest.NewRequest(http.MethodGet, "/js/ui-guard.js", nil))
	if guardRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/ui-guard.js, got %d", guardRec.Code)
	}
	guardBody := guardRec.Body.String()
	for _, token := range []string{"contextmenu", "F12", "preventDefault"} {
		if !strings.Contains(guardBody, token) {
			t.Fatalf("ui-guard.js missing %q", token)
		}
	}

	for _, pagePath := range []string{"/", "/login", "/tbsgagtech/v1/modules/devices/demo"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pagePath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", pagePath, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `/js/ui-guard.js`) {
			t.Fatalf("page %s missing /js/ui-guard.js include", pagePath)
		}
	}
}

func TestGUT064_VietnamUTCPlus7DisplayConversion(t *testing.T) {
	router, _ := setupTestRouter(t)

	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	if iconsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/icons.js, got %d", iconsRec.Code)
	}
	if !strings.Contains(iconsRec.Body.String(), "window.ERPTime") || !strings.Contains(iconsRec.Body.String(), "VN_OFFSET_MS") {
		t.Fatal("icons.js missing window.ERPTime / VN_OFFSET_MS")
	}

	checks := []struct {
		path   string
		tokens []string
	}{
		{"/", []string{"UTC+7 (VN)", "Last Reported (UTC+7)", "Time (UTC+7)", "Timestamp (UTC+7)"}},
		{"/tbsgagtech/v1/modules/devices/demo", []string{"UTC+7"}},
		{"/js/app.js", []string{"ERPTime.formatDateTime", "UTC+7"}},
		{"/js/module-view.js", []string{"ERPTime.formatTableDateTime", "UTC+7"}},
		{"/js/charts.js", []string{"ERPTime.formatDateTime", "UTC+7"}},
		{"/js/login-u062.js", []string{"fmtVnLogin", "UTC+7"}},
	}
	for _, tc := range checks {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, tok := range tc.tokens {
			if !strings.Contains(body, tok) {
				t.Fatalf("%s missing UTC+7 token %q", tc.path, tok)
			}
		}
	}
}

func TestGUT065_MobileGridAntiBlowoutAndForecastCardCSS(t *testing.T) {
	router, _ := setupTestRouter(t)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", rec.Code)
	}
	css := rec.Body.String()
	for _, tok := range []string{
		"min-width: 0;",
		".data-table.mobile-cards",
		"content: attr(data-label);",
		"flex: 0 0 158px;",
		".forecast-day-card .weather-sym-badge",
		"#securityPostureGrid",
		"#quickSearchBtn span:not(.sr-only)",
	} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing mobile layout token %q", tok)
		}
	}
	if strings.Contains(css, "grid-template-columns: repeat(3, minmax(0, 1fr))") {
		t.Fatal("app.css still contains conflicting 480px .forecast-symbol-strip grid override")
	}
}

func TestGUT066_MobileStackedCardsMarkupAndDataLabels(t *testing.T) {
	router, _ := setupTestRouter(t)

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	indexHTML := indexRec.Body.String()
	if strings.Count(indexHTML, "mobile-cards") < 8 {
		t.Fatalf("expected at least 8 mobile-cards tables in index.html, got %d", strings.Count(indexHTML, "mobile-cards"))
	}
	for _, ariaTok := range []string{`aria-label="Quick Search"`, `aria-label="Sync Now"`, `aria-label="Toggle Theme"`} {
		if !strings.Contains(indexHTML, ariaTok) {
			t.Fatalf("index.html missing compact button accessibility attribute %s", ariaTok)
		}
	}

	modHTMLRec := httptest.NewRecorder()
	router.ServeHTTP(modHTMLRec, httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/demo", nil))
	if modHTMLRec.Code != http.StatusOK || !strings.Contains(modHTMLRec.Body.String(), "mobile-cards") {
		t.Fatalf("module-view.html missing mobile-cards class (status=%d)", modHTMLRec.Code)
	}

	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	appJS := appRec.Body.String()
	for _, lbl := range []string{
		`data-label="Last Reported (UTC+7)"`,
		`data-label="Rain 1h (mm)"`,
		`data-label="GPS Position"`,
		`data-label="Actions"`,
		`data-label="Condition"`,
		`data-label="Chain Hash"`,
		`data-label="Thời gian (UTC+7)"`,
	} {
		if !strings.Contains(appJS, lbl) {
			t.Fatalf("app.js missing %s", lbl)
		}
	}

	modJSRec := httptest.NewRecorder()
	router.ServeHTTP(modJSRec, httptest.NewRequest(http.MethodGet, "/js/module-view.js", nil))
	modJS := modJSRec.Body.String()
	for _, lbl := range []string{`data-label="Thời gian (UTC+7)"`, `data-label="Độ sâu"`, `data-label="Tốc độ gió TB"`} {
		if !strings.Contains(modJS, lbl) {
			t.Fatalf("module-view.js missing %s", lbl)
		}
	}
}

func TestGUT067_MobileDeviceHeaderMetaChipsAndSoilChips(t *testing.T) {
	router, _ := setupTestRouter(t)

	for _, tc := range []struct {
		path   string
		tokens []string
	}{
		{"/css/app.css", []string{".detail-meta-chips", ".sensor-status-group", ".soil-meta-chips", ".badge.badge-wrap"}},
		{"/js/app.js", []string{"detail-meta-chips", "detail-meta-chip", "sensor-status-group", "badge-wrap"}},
		{"/js/charts.js", []string{"soil-meta-chips", "soil-chip"}},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, tok := range tc.tokens {
			if !strings.Contains(body, tok) {
				t.Fatalf("%s missing chip token %q", tc.path, tok)
			}
		}
	}
}

func TestGUT068_MobileApiIsoPageAndCanvasViewportClamp(t *testing.T) {
	router, _ := setupTestRouter(t)

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", cssRec.Code)
	}
	css := cssRec.Body.String()
	for _, tok := range []string{
		"minmax(0, 1fr)",
		"minmax(0, 1.15fr)",
		"width: 100%; max-width: 100%; overflow-x: clip;",
		"max-width: 100%; min-width: 0; overflow: hidden;",
	} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing viewport clamp rule %q", tok)
		}
	}

	chartRec := httptest.NewRecorder()
	router.ServeHTTP(chartRec, httptest.NewRequest(http.MethodGet, "/js/charts.js", nil))
	if chartRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/charts.js, got %d", chartRec.Code)
	}
	chartJS := chartRec.Body.String()
	for _, tok := range []string{"viewportCap", "canvas.style.maxWidth"} {
		if !strings.Contains(chartJS, tok) {
			t.Fatalf("charts.js missing canvas viewport clamp token %q", tok)
		}
	}
}

func TestGUT069_AutoCacheBustingVersionEndpointAndAutoReload(t *testing.T) {
	router, _ := setupTestRouter(t)

	verRec := httptest.NewRecorder()
	router.ServeHTTP(verRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/version", nil))
	if verRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/erp/v1/version, got %d", verRec.Code)
	}
	if !strings.Contains(verRec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("version endpoint missing no-store Cache-Control: %q", verRec.Header().Get("Cache-Control"))
	}
	var verPayload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(verRec.Body.Bytes(), &verPayload); err != nil || len(verPayload.Version) != 12 {
		t.Fatalf("expected 12-char version hash in /api/erp/v1/version, got %q (err=%v)", verPayload.Version, err)
	}

	for _, pagePath := range []string{"/", "/login", "/tbsgagtech/v1/modules/devices/demo"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pagePath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", pagePath, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("%s missing Cache-Control no-store, got %q", pagePath, rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("X-App-Version") != verPayload.Version {
			t.Fatalf("%s X-App-Version mismatch: got %q want %q", pagePath, rec.Header().Get("X-App-Version"), verPayload.Version)
		}
		html := rec.Body.String()
		metaNeedle := `<meta name="app-build-version" content="` + verPayload.Version + `"`
		if !strings.Contains(html, metaNeedle) {
			t.Fatalf("%s missing meta %s", pagePath, metaNeedle)
		}
		if !strings.Contains(html, "?v="+verPayload.Version) {
			t.Fatalf("%s missing ?v=%s query on local assets", pagePath, verPayload.Version)
		}
	}

	vCSS := httptest.NewRecorder()
	router.ServeHTTP(vCSS, httptest.NewRequest(http.MethodGet, "/css/app.css?v="+verPayload.Version, nil))
	if vCSS.Code != http.StatusOK || !strings.Contains(vCSS.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("versioned CSS missing immutable Cache-Control: code=%d cc=%q", vCSS.Code, vCSS.Header().Get("Cache-Control"))
	}

	rawCSS := httptest.NewRecorder()
	router.ServeHTTP(rawCSS, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if rawCSS.Code != http.StatusOK || !strings.Contains(rawCSS.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("unversioned CSS missing no-cache Cache-Control: code=%d cc=%q", rawCSS.Code, rawCSS.Header().Get("Cache-Control"))
	}

	guardRec := httptest.NewRecorder()
	router.ServeHTTP(guardRec, httptest.NewRequest(http.MethodGet, "/js/ui-guard.js", nil))
	guardJS := guardRec.Body.String()
	for _, tok := range []string{"/api/erp/v1/version", "visibilitychange", "pageshow", "location.reload"} {
		if !strings.Contains(guardJS, tok) {
			t.Fatalf("ui-guard.js missing auto-reload hook %q", tok)
		}
	}
}

func TestGUT070_TokenManualResetAndTTLAutoRotation(t *testing.T) {
	router, _ := setupTestRouter(t)

	polRec := httptest.NewRecorder()
	router.ServeHTTP(polRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/tokens/policy", nil))
	if polRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/erp/v1/tokens/policy, got %d: %s", polRec.Code, polRec.Body.String())
	}
	var polResp struct {
		Policy struct {
			Generation        int  `json:"generation"`
			TTLDays           int  `json:"ttl_days"`
			AutoRotateEnabled bool `json:"auto_rotate_enabled"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(polRec.Body.Bytes(), &polResp); err != nil {
		t.Fatalf("decode policy failed: %v", err)
	}
	if polResp.Policy.TTLDays != 7 || !polResp.Policy.AutoRotateEnabled || polResp.Policy.Generation < 1 {
		t.Fatalf("unexpected default token policy: %+v", polResp.Policy)
	}
	initGen := polResp.Policy.Generation

	fetchFirstDeviceToken := func() string {
		catRec := httptest.NewRecorder()
		router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
		if catRec.Code != http.StatusOK {
			t.Fatalf("catalog failed: %d %s", catRec.Code, catRec.Body.String())
		}
		var cat struct {
			Devices []struct {
				Token string `json:"token"`
			} `json:"devices"`
		}
		if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
			t.Fatalf("unexpected catalog response: err=%v body=%s", err, catRec.Body.String())
		}
		return cat.Devices[0].Token
	}

	oldTok := fetchFirstDeviceToken()
	oldValidRec := httptest.NewRecorder()
	router.ServeHTTP(oldValidRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+oldTok, nil))
	if oldValidRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for old token before rotation, got %d: %s", oldValidRec.Code, oldValidRec.Body.String())
	}

	rotReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"GUT070 manual reset"}`))
	rotReq.Header.Set("Content-Type", "application/json")
	rotRec := httptest.NewRecorder()
	router.ServeHTTP(rotRec, rotReq)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/erp/v1/tokens/rotate, got %d: %s", rotRec.Code, rotRec.Body.String())
	}
	var rotResp struct {
		Policy struct {
			Generation int `json:"generation"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(rotRec.Body.Bytes(), &rotResp); err != nil {
		t.Fatalf("decode rotate response failed: %v", err)
	}
	if rotResp.Policy.Generation != initGen+1 {
		t.Fatalf("expected generation %d after rotate, got %d", initGen+1, rotResp.Policy.Generation)
	}

	oldRejectedRec := httptest.NewRecorder()
	router.ServeHTTP(oldRejectedRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+oldTok, nil))
	if oldRejectedRec.Code != http.StatusBadRequest && oldRejectedRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 400/401 for old token after rotation, got %d: %s", oldRejectedRec.Code, oldRejectedRec.Body.String())
	}
	if !strings.Contains(oldRejectedRec.Body.String(), "INVALID_RESOURCE_TOKEN") {
		t.Fatalf("expected INVALID_RESOURCE_TOKEN error code, got %s", oldRejectedRec.Body.String())
	}

	newTok := fetchFirstDeviceToken()
	if newTok == oldTok {
		t.Fatalf("expected rotated device token to differ from old token %q", oldTok)
	}
	newValidRec := httptest.NewRecorder()
	router.ServeHTTP(newValidRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/"+newTok, nil))
	if newValidRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for new rotated token, got %d: %s", newValidRec.Code, newValidRec.Body.String())
	}

	updReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/policy", strings.NewReader(`{"ttl_days":30,"auto_rotate_enabled":true}`))
	updReq.Header.Set("Content-Type", "application/json")
	updRec := httptest.NewRecorder()
	router.ServeHTTP(updRec, updReq)
	if updRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/erp/v1/tokens/policy, got %d: %s", updRec.Code, updRec.Body.String())
	}
	var updResp struct {
		Policy struct {
			TTLDays           int  `json:"ttl_days"`
			AutoRotateEnabled bool `json:"auto_rotate_enabled"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(updRec.Body.Bytes(), &updResp); err != nil {
		t.Fatalf("decode updated policy failed: %v", err)
	}
	if updResp.Policy.TTLDays != 30 || !updResp.Policy.AutoRotateEnabled {
		t.Fatalf("expected ttl_days=30 and auto_rotate_enabled=true, got %+v", updResp.Policy)
	}
}

func TestGUT071_APIAccessTrackingHybridMACIPAndCounts(t *testing.T) {
	router, _ := setupTestRouter(t)

	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
	var cat struct {
		Devices []struct {
			Token string `json:"token"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
		t.Fatalf("catalog decode failed: %v %s", err, catRec.Body.String())
	}
	tok := cat.Devices[0].Token
	iphoneUA := "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"

	hitWithHeaders := func(path, mac, ip, ua string, wantCode int) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if mac != "" {
			req.Header.Set("X-Device-MAC", mac)
		}
		if ip != "" {
			req.Header.Set("X-Forwarded-For", ip)
		}
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != wantCode {
			t.Fatalf("GET %s expected %d, got %d: %s", path, wantCode, rec.Code, rec.Body.String())
		}
	}

	hitWithHeaders("/tbsgagtech/v1/modules/devices/"+tok, "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusOK)
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/"+tok, "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusOK)
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/"+tok, "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusOK)
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/dev_invalid", "aa-bb-cc-dd-ee-01", "203.0.113.10", iphoneUA, http.StatusBadRequest)

	sumRec := httptest.NewRecorder()
	router.ServeHTTP(sumRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
	if sumRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for access summary, got %d", sumRec.Code)
	}
	var sum service.AccessSummary
	if err := json.Unmarshal(sumRec.Body.Bytes(), &sum); err != nil {
		t.Fatalf("decode access summary failed: %v", err)
	}
	var macDev *service.AccessDeviceRecord
	for i := range sum.Devices {
		if sum.Devices[i].MACAddress == "AA:BB:CC:DD:EE:01" {
			macDev = &sum.Devices[i]
			break
		}
	}
	if macDev == nil {
		t.Fatalf("expected normalized MAC AA:BB:CC:DD:EE:01 in access summary, got %+v", sum.Devices)
	}
	if macDev.MACSource != "HEADER_X_DEVICE_MAC" ||
		macDev.ClientIP != "203.0.113.10" ||
		macDev.AccessCount != 4 ||
		macDev.PageHits != 1 ||
		macDev.APIHits != 3 ||
		macDev.DeniedHits != 1 ||
		!strings.HasPrefix(macDev.DeviceFingerprint, "FP-") ||
		len(macDev.DeviceFingerprint) <= 3 {
		t.Fatalf("unexpected MAC device tracking record: %+v", *macDev)
	}

	// Fallback fingerprint tracking without X-Device-MAC
	hitWithHeaders("/api/tbsgagtech/v1/modules/devices/"+tok, "", "198.51.100.77", "Windows NT 10.0 Chrome/125.0", http.StatusOK)

	sumRec2 := httptest.NewRecorder()
	router.ServeHTTP(sumRec2, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
	if sumRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for second access summary, got %d", sumRec2.Code)
	}
	var sum2 service.AccessSummary
	if err := json.Unmarshal(sumRec2.Body.Bytes(), &sum2); err != nil {
		t.Fatalf("decode second access summary failed: %v", err)
	}
	var fpDev *service.AccessDeviceRecord
	for i := range sum2.Devices {
		if sum2.Devices[i].ClientIP == "198.51.100.77" {
			fpDev = &sum2.Devices[i]
			break
		}
	}
	if fpDev == nil {
		t.Fatalf("expected fallback device with IP 198.51.100.77, got %+v", sum2.Devices)
	}
	if fpDev.MACSource != "INTERNET_FINGERPRINT" || !strings.HasPrefix(fpDev.DeviceFingerprint, "FP-") || fpDev.AccessCount != 1 {
		t.Fatalf("unexpected fallback fingerprint device record: %+v", *fpDev)
	}
}

func TestGUT072_DailyEmailReport0700DryRunAndPreview(t *testing.T) {
	router, _ := setupTestRouter(t)

	getRec1 := httptest.NewRecorder()
	router.ServeHTTP(getRec1, httptest.NewRequest(http.MethodGet, "/api/erp/v1/reports/daily", nil))
	if getRec1.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/erp/v1/reports/daily, got %d", getRec1.Code)
	}
	var daily1 struct {
		Mode           string                      `json:"mode"`
		RecipientEmail string                      `json:"recipient_email"`
		ScheduleVN     string                      `json:"schedule_vn"`
		Reports        []service.EmailReportRecord `json:"reports"`
	}
	if err := json.Unmarshal(getRec1.Body.Bytes(), &daily1); err != nil {
		t.Fatalf("decode daily reports failed: %v", err)
	}
	if daily1.Mode != "DRY_RUN_PREVIEW" || daily1.RecipientEmail != "phphuc0539@gmail.com" || daily1.ScheduleVN != "07:00 UTC+7" {
		t.Fatalf("unexpected daily report config: %+v", daily1)
	}

	// Generate access traffic containing XSS payloads in User-Agent and X-Forwarded-For
	xssReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_invalid", nil)
	xssReq.Header.Set("User-Agent", `<script>alert("ua-xss")</script>`)
	xssReq.Header.Set("X-Forwarded-For", `203.0.113.55<script>alert("ip-xss")</script>`)
	xssRec := httptest.NewRecorder()
	router.ServeHTTP(xssRec, xssReq)
	if xssRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid token, got %d", xssRec.Code)
	}

	sendRec := httptest.NewRecorder()
	router.ServeHTTP(sendRec, httptest.NewRequest(http.MethodPost, "/api/erp/v1/reports/send-now", nil))
	if sendRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/erp/v1/reports/send-now, got %d: %s", sendRec.Code, sendRec.Body.String())
	}
	var sendResp struct {
		OK     bool                      `json:"ok"`
		Mode   string                    `json:"mode"`
		Report service.EmailReportRecord `json:"report"`
	}
	if err := json.Unmarshal(sendRec.Body.Bytes(), &sendResp); err != nil {
		t.Fatalf("decode send-now response failed: %v", err)
	}
	if !sendResp.OK || sendResp.Report.DeliveryMode != "DRY_RUN_PREVIEW" || sendResp.Report.RecipientEmail != "phphuc0539@gmail.com" {
		t.Fatalf("unexpected send-now report metadata: %+v", sendResp)
	}
	bodyHTML := sendResp.Report.BodyHTML
	if strings.TrimSpace(bodyHTML) == "" || !strings.Contains(bodyHTML, "Tổng lượt (24h)") {
		t.Fatalf("expected non-empty body_html with summary metrics, got %q", bodyHTML)
	}
	if strings.Contains(bodyHTML, "<script>") {
		t.Fatalf("raw <script> tag must be escaped in daily report body_html: %s", bodyHTML)
	}
	if !strings.Contains(bodyHTML, "&lt;script&gt;") {
		t.Fatalf("expected escaped &lt;script&gt; in body_html from client metadata")
	}

	getRec2 := httptest.NewRecorder()
	router.ServeHTTP(getRec2, httptest.NewRequest(http.MethodGet, "/api/erp/v1/reports/daily", nil))
	if getRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for second GET /api/erp/v1/reports/daily, got %d", getRec2.Code)
	}
	var daily2 struct {
		Reports []service.EmailReportRecord `json:"reports"`
	}
	if err := json.Unmarshal(getRec2.Body.Bytes(), &daily2); err != nil {
		t.Fatalf("decode second daily reports failed: %v", err)
	}
	if len(daily2.Reports) < 1 {
		t.Fatalf("expected at least 1 report in reports list, got %d", len(daily2.Reports))
	}
}

func TestGUT073_Phase2UIControlsMobileCardsAndSessionAuth(t *testing.T) {
	router, _ := setupTestRouter(t)

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	html := indexRec.Body.String()
	for _, tok := range []string{
		"tokenTtlSelect",
		"saveTokenPolicyBtn",
		"rotateTokenNowBtn",
		"quickRotateTokenBtn",
		"accessDevicesBody",
		"accessLogsBody",
		"sendDailyReportBtn",
		"dailyReportPreviewFrame",
		`sandbox=""`,
		"mobile-cards",
	} {
		if !strings.Contains(html, tok) {
			t.Fatalf("index.html missing Phase 2 UI element %q", tok)
		}
	}
	if strings.Contains(strings.ToLower(html), "onclick=") {
		t.Fatalf("index.html must not contain inline onclick= handlers")
	}

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", cssRec.Code)
	}
	css := cssRec.Body.String()
	for _, tok := range []string{".data-table.mobile-cards", ".report-preview-frame", ".phase2-controls-row", "@media (max-width: 768px)"} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing Phase 2 mobile card / preview rule %q", tok)
		}
	}

	jsRec := httptest.NewRecorder()
	router.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if jsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/app.js, got %d", jsRec.Code)
	}
	appJS := jsRec.Body.String()
	for _, tok := range []string{
		"tokenTtlSelect",
		"saveTokenPolicyBtn",
		"rotateTokenNowBtn",
		"quickRotateTokenBtn",
		"accessDevicesBody",
		"accessLogsBody",
		"sendDailyReportBtn",
		"dailyReportPreviewFrame",
	} {
		if !strings.Contains(appJS, tok) {
			t.Fatalf("app.js missing Phase 2 control binding %q", tok)
		}
	}
	if strings.Contains(strings.ToLower(appJS), "onclick=") {
		t.Fatalf("app.js must not contain inline onclick= handlers")
	}

	// Session auth bypass for RequireAPIKey=true mutations
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gut073-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	if err := h.auth.RegisterUser("gut073admin@tanbaocorp.vn", "GUT073 Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatal(err)
	}
	secRouter := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "secret",
	})

	unauthRec := httptest.NewRecorder()
	secRouter.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"unauth"}`)))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated POST /api/erp/v1/tokens/rotate, got %d", unauthRec.Code)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"gut073admin@tanbaocorp.vn","password":"AdminPass!2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	secRouter.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK || len(loginRec.Result().Cookies()) == 0 {
		t.Fatalf("expected 200 and session cookie from /api/auth/login, got %d %s", loginRec.Code, loginRec.Body.String())
	}

	authRotReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"session-auth"}`))
	authRotReq.Header.Set("Content-Type", "application/json")
	authRotReq.AddCookie(loginRec.Result().Cookies()[0])
	authRotRec := httptest.NewRecorder()
	secRouter.ServeHTTP(authRotRec, authRotReq)
	if authRotRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for session-authenticated POST /api/erp/v1/tokens/rotate, got %d: %s", authRotRec.Code, authRotRec.Body.String())
	}
}

func TestGUT074_AccessMonitorPaginationUIContracts(t *testing.T) {
	router, _ := setupTestRouter(t)

	// 1. Verify index.html & security headers
	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /, got %d", indexRec.Code)
	}
	if indexRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", indexRec.Header().Get("X-Content-Type-Options"))
	}
	if indexRec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("expected X-Frame-Options=DENY, got %q", indexRec.Header().Get("X-Frame-Options"))
	}
	csp := indexRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("expected strict CSP script-src 'self', got %q", csp)
	}
	html := indexRec.Body.String()
	for _, tok := range []string{
		`id="accessDevicesBody"`,
		`id="accessDevicesPagination"`,
		`id="accessLogsBody"`,
		`id="accessLogsPagination"`,
		"table-pagination",
		"mobile-cards",
	} {
		if !strings.Contains(html, tok) {
			t.Fatalf("index.html missing Access Monitor pagination/layout token %q", tok)
		}
	}
	if strings.Contains(strings.ToLower(html), "onclick=") {
		t.Fatalf("index.html must not contain inline onclick= attributes (CSP violation)")
	}

	// 2. Verify /css/app.css rules
	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	if cssRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /css/app.css, got %d", cssRec.Code)
	}
	css := cssRec.Body.String()
	for _, tok := range []string{".table-pagination", ".page-controls", ".page-btn", ".data-table.mobile-cards"} {
		if !strings.Contains(css, tok) {
			t.Fatalf("app.css missing required pagination/mobile-card rule %q", tok)
		}
	}

	// 3. Verify /js/app.js pagination contracts & XSS/CSP compliance
	jsRec := httptest.NewRecorder()
	router.ServeHTTP(jsRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if jsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /js/app.js, got %d", jsRec.Code)
	}
	appJS := jsRec.Body.String()

	if !strings.Contains(appJS, "const PAGE_SIZE = 5;") {
		t.Fatalf("app.js must preserve const PAGE_SIZE = 5;")
	}
	if !strings.Contains(appJS, "const ACCESS_PAGE_SIZE = 5;") {
		t.Fatalf("app.js must define const ACCESS_PAGE_SIZE = 5;")
	}
	if !strings.Contains(appJS, "accessFetchSeq") {
		t.Fatalf("app.js must guard concurrent Access Monitoring fetches with accessFetchSeq")
	}
	if strings.Contains(appJS, "20 records/page") {
		t.Fatalf("app.js must not hardcode '20 records/page' in renderTablePagination")
	}
	if !strings.Contains(appJS, "${pageSize} records/page") {
		t.Fatalf("app.js renderTablePagination empty state must use ${pageSize} records/page")
	}
	if strings.Contains(strings.ToLower(appJS), "onclick=") {
		t.Fatalf("app.js must not contain inline onclick= attributes (CSP compliance)")
	}

	// Verify buildAccessSummaryUrl passes all 4 query params
	buildIdx := strings.Index(appJS, "function buildAccessSummaryUrl()")
	if buildIdx < 0 {
		t.Fatal("app.js missing function buildAccessSummaryUrl()")
	}
	buildEnd := strings.Index(appJS[buildIdx:], "function renderAccessMonitor")
	if buildEnd < 0 {
		t.Fatal("app.js missing function renderAccessMonitor")
	}
	buildBlock := appJS[buildIdx : buildIdx+buildEnd]
	for _, param := range []string{"devices_page=", "devices_page_size=", "logs_page=", "logs_page_size="} {
		if !strings.Contains(buildBlock, param) {
			t.Fatalf("buildAccessSummaryUrl missing query parameter %q", param)
		}
	}

	// Verify renderAccessMonitor preserves escapeHtml(, data-label=, and wires both pagination containers
	renderStart := strings.Index(appJS, "function renderAccessMonitor")
	renderEnd := strings.Index(appJS[renderStart:], "function renderDailyReports")
	if renderStart < 0 || renderEnd < 0 {
		t.Fatal("unable to locate renderAccessMonitor block in app.js")
	}
	renderBlock := appJS[renderStart : renderStart+renderEnd]
	for _, tok := range []string{
		"accessDevicesPagination",
		"accessLogsPagination",
		"ACCESS_PAGE_SIZE",
		"escapeHtml(",
		"data-label=",
	} {
		if !strings.Contains(renderBlock, tok) {
			t.Fatalf("renderAccessMonitor missing required contract token %q", tok)
		}
	}
}

type hoursSpyBridge struct {
	apiTestBridge
	requestedHours []int
}

func (b *hoursSpyBridge) FetchTelemetryHistory(ctx context.Context, pid, did string, hours int, cid string) ([]domain.TelemetryReading, error) {
	b.requestedHours = append(b.requestedHours, hours)
	return b.apiTestBridge.FetchTelemetryHistory(ctx, pid, did, hours, cid)
}

func TestDeviceModuleHoursQueryForwardingAndClamp(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	spy := &hoursSpyBridge{}
	svc := service.NewERPService(store, spy, hub, log)
	if err := svc.SyncOnce(context.Background(), "cid-hours"); err != nil {
		t.Fatalf("SyncOnce failed: %v", err)
	}
	h := NewHandler(svc, store, hub, log)
	router := NewRouter(h, log)

	tok, err := h.tokens.EncodeDeviceToken("p1", "d1")
	if err != nil {
		t.Fatalf("EncodeDeviceToken failed: %v", err)
	}
	baseURL := "/api/tbsgagtech/v1/modules/devices/" + tok

	cases := []struct {
		query string
		want  int
	}{
		{"", 24},
		{"?hours=168", 168},
		{"?hours=720", 720},
		{"?hours=9999", 720},
		{"?hours=-5", 24},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, baseURL+tc.query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", baseURL+tc.query, rec.Code, rec.Body.String())
		}
	}
	if len(spy.requestedHours) != len(cases) {
		t.Fatalf("expected %d bridge calls, got %d", len(cases), len(spy.requestedHours))
	}
	for i, tc := range cases {
		if spy.requestedHours[i] != tc.want {
			t.Fatalf("case %q: expected hours=%d forwarded to service/bridge, got %d", tc.query, tc.want, spy.requestedHours[i])
		}
	}
}
