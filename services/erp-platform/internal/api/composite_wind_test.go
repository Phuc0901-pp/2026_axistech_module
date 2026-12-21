package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/bridgeclient"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

type windTestBridge struct {
	apiTestBridge
}

func (w *windTestBridge) FetchTelemetryHistory(_ context.Context, _ string, did string, _ int, _ string) ([]domain.TelemetryReading, error) {
	now := time.Now().UTC()
	dir := 202.5
	spd := 12.4
	return []domain.TelemetryReading{
		{DeviceID: did, ExternalID: "79DAAFB4", SourceCode: "weather", Metric: "wind_direction", Value: &dir, Unit: "°", TimestampUTC: now},
		{DeviceID: did, ExternalID: "79DAAFB4", SourceCode: "weather", Metric: "wind_speed", Value: &spd, Unit: "km/h", TimestampUTC: now},
	}, nil
}

func TestGUT082_WindDirectionAndCompositeModuleAPI(t *testing.T) {
	// 1. Token codec lifecycle for cmp_ composite tokens
	codec := security.NewResourceTokenCodec("gut082-test-seed")
	if _, err := codec.EncodeCompositeToken(security.CompositeTokenClaims{}); err == nil {
		t.Fatal("expected error for empty composite token claims")
	}
	tooMany := make([]security.CompositeDeviceRef, security.MaxCompositeDevices+1)
	for i := range tooMany {
		tooMany[i] = security.CompositeDeviceRef{ProjectID: "p1", DeviceID: string(rune('a' + i))}
	}
	if _, err := codec.EncodeCompositeToken(security.CompositeTokenClaims{Devices: tooMany}); err == nil {
		t.Fatal("expected error for >MaxCompositeDevices composite token")
	}

	cmpTok, err := codec.EncodeCompositeToken(security.CompositeTokenClaims{
		Title:     "TanBao Bundle",
		Devices:   []security.CompositeDeviceRef{{ProjectID: "p1", DeviceID: "d1"}, {ProjectID: "p1", DeviceID: "d1"}},
		Forecasts: []security.CompositeForecastRef{{ProjectID: "p1", Latitude: 11.69, Longitude: 106.85}},
	})
	if err != nil {
		t.Fatalf("EncodeCompositeToken failed: %v", err)
	}
	if !strings.HasPrefix(cmpTok, security.CompositeTokenPrefix) {
		t.Fatalf("expected cmp_ prefix, got %q", cmpTok)
	}
	decoded, err := codec.DecodeCompositeToken(cmpTok)
	if err != nil {
		t.Fatalf("DecodeCompositeToken failed: %v", err)
	}
	if decoded.Title != "TanBao Bundle" || len(decoded.Devices) != 1 || len(decoded.Forecasts) != 1 {
		t.Fatalf("unexpected decoded composite claims: %+v", decoded)
	}
	codec.RotateManual("admin", "gut082-rotation-test")
	if _, err := codec.DecodeCompositeToken(cmpTok); err == nil {
		t.Fatal("expected rotated cmp_ token to be rejected")
	}

	// 2. End-to-end API checks: wind_direction companion_speed_points & composite RBAC/embed
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &windTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gut082-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "gut082-api-key",
	})

	// Seed a viewer account to verify RBAC
	if err := h.auth.RegisterUser("viewer@tanbaocorp.vn", "Viewer", "VIEWER", "ViewerPass!2026"); err != nil {
		t.Fatalf("failed to seed viewer user: %v", err)
	}
	_, viewerCookie := loginTestUser(t, router, "viewer@tanbaocorp.vn", "ViewerPass!2026", "10.0.0.10:1234", nil)
	if viewerCookie == nil {
		t.Fatal("expected viewer login cookie")
	}

	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gut082-api-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	if catRec.Code != http.StatusOK {
		t.Fatalf("catalog expected 200, got %d", catRec.Code)
	}
	var cat struct {
		Devices []struct {
			Token  string `json:"token"`
			APIURL string `json:"api_url"`
		} `json:"devices"`
		Forecasts []struct {
			Token string `json:"token"`
		} `json:"forecasts"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil {
		t.Fatalf("unmarshal catalog failed: %v", err)
	}
	if len(cat.Devices) == 0 || len(cat.Forecasts) == 0 {
		t.Fatalf("expected seeded device and forecast tokens, got devs=%d fcs=%d", len(cat.Devices), len(cat.Forecasts))
	}

	// Verify companion_speed_points on wind_direction
	wdReq := httptest.NewRequest(http.MethodGet, cat.Devices[0].APIURL+"?metric=wind_direction", nil)
	wdRec := httptest.NewRecorder()
	router.ServeHTTP(wdRec, wdReq)
	if wdRec.Code != http.StatusOK {
		t.Fatalf("wind_direction device module expected 200, got %d", wdRec.Code)
	}
	if !strings.Contains(wdRec.Body.String(), `"companion_speed_points"`) {
		t.Fatalf("expected companion_speed_points in wind_direction payload, got: %s", wdRec.Body.String())
	}

	createBody := `{"title":"Cluster A","device_tokens":["` + cat.Devices[0].Token + `"],"forecast_tokens":["` + cat.Forecasts[0].Token + `"]}`

	// Unauthenticated POST -> 401
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(createBody)))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated composite POST expected 401, got %d", unauthRec.Code)
	}

	// VIEWER cookie POST -> 403
	viewerReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(createBody))
	viewerReq.AddCookie(viewerCookie)
	viewerRec := httptest.NewRecorder()
	router.ServeHTTP(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusForbidden {
		t.Fatalf("VIEWER composite POST expected 403, got %d", viewerRec.Code)
	}

	// API Key POST -> 201
	createReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(createBody))
	createReq.Header.Set("X-API-Key", "gut082-api-key")
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("authorized composite POST expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Token         string `json:"token"`
		APIURL        string `json:"api_url"`
		UIURL         string `json:"ui_url"`
		DeviceCount   int    `json:"device_count"`
		ForecastCount int    `json:"forecast_count"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created composite failed: %v", err)
	}
	if !strings.HasPrefix(created.Token, "cmp_") || created.DeviceCount != 1 || created.ForecastCount != 1 {
		t.Fatalf("unexpected created composite payload: %+v", created)
	}

	// Public GET on opaque cmp_ API URL -> 200 with devices & forecasts
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, created.APIURL, nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET %s expected 200, got %d", created.APIURL, getRec.Code)
	}
	if !strings.Contains(getRec.Body.String(), `"Cluster A"`) || !strings.Contains(getRec.Body.String(), `"devices"`) || !strings.Contains(getRec.Body.String(), `"forecasts"`) {
		t.Fatalf("composite GET missing expected fields: %s", getRec.Body.String())
	}

	// GET standalone composite HTML page -> 200 & allows iframe embedding
	pageRec := httptest.NewRecorder()
	router.ServeHTTP(pageRec, httptest.NewRequest(http.MethodGet, created.UIURL+"?embed=1", nil))
	if pageRec.Code != http.StatusOK {
		t.Fatalf("GET %s expected 200, got %d", created.UIURL, pageRec.Code)
	}
	if pageRec.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("composite embed page should not send X-Frame-Options, got %q", pageRec.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(pageRec.Header().Get("Content-Security-Policy"), "frame-ancestors *") {
		t.Fatalf("expected frame-ancestors * on composite page, got CSP=%q", pageRec.Header().Get("Content-Security-Policy"))
	}

	// 3. Static asset checks
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}
	for p, mustContain := range map[string][]string{
		"/index.html":       {`id="apiModuleCompositeControls"`, `data-api-mode="composite"`, `id="createCompositeBtn"`},
		"/module-view.html": {`id="compositeSidebar"`, `id="compositeSidebarDevices"`, `id="compositeSidebarForecasts"`},
		"/js/icons.js":      {"windDirectionInfo", "windDirectionBadgeHtml"},
		"/js/charts.js":     {`"wind_direction"`, "drawCompassRose", "drawWindArrow"},
		"/js/app.js":        {"renderCompositeBuilder", "createCompositeBtn", "windDirectionBadgeHtml"},
		"/js/module-view.js": {"renderCompositeSidebar", "companion_speed_points", "windDirectionBadgeHtml"},
	} {
		body := fetch(p)
		for _, tok := range mustContain {
			if !strings.Contains(body, tok) {
				t.Fatalf("%s missing expected token %q", p, tok)
			}
		}
		lower := strings.ToLower(body)
		for _, forbidden := range []string{"onclick=", "onchange="} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s must not contain inline handler %q", p, forbidden)
			}
		}
	}
	_ = bridgeclient.BridgeSSEEvent{}
}

func TestGUT083_CompositeMapCompareMotionAndGuidedTour(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(16)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &windTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "gut083-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "gut083-api-key",
	})

	// 1. Catalog exposes device coordinates
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gut083-api-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	if catRec.Code != http.StatusOK {
		t.Fatalf("catalog expected 200, got %d", catRec.Code)
	}
	if !strings.Contains(catRec.Body.String(), `"coordinates"`) {
		t.Fatalf("catalog missing device coordinates: %s", catRec.Body.String())
	}

	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil {
		t.Fatalf("unmarshal catalog failed: %v", err)
	}
	if len(cat.Devices) == 0 || len(cat.Forecasts) == 0 {
		t.Fatalf("expected devices and forecasts in catalog")
	}

	// 2. Composite payload exposes fields alongside devices & forecasts
	createBody := `{"title":"Map Bundle","device_tokens":["` + cat.Devices[0].Token + `"],"forecast_tokens":["` + cat.Forecasts[0].Token + `"]}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite", strings.NewReader(createBody))
	createReq.Header.Set("X-API-Key", "gut083-api-key")
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("composite create expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		APIURL string `json:"api_url"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created failed: %v", err)
	}
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, created.APIURL, nil))
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), `"fields"`) {
		t.Fatalf("composite GET expected 200 with fields, got %d: %s", getRec.Code, getRec.Body.String())
	}

	// 3. Static contracts for multi-GPS map, comparison table, realtime motion, and guided tour
	fetch := func(p string) string {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, p, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, r.Code)
		}
		return r.Body.String()
	}
	for p, tokens := range map[string][]string{
		"/index.html":          {`/css/guided-tour.css`, `/js/guided-tour.js`, `id="tourGuideBtn"`},
		"/module-view.html":    {`/css/guided-tour.css`, `/js/guided-tour.js`, `id="standaloneTourBtn"`, `id="compositeCompareCard"`, `id="compositeCompareTableBody"`},
		"/css/guided-tour.css": {"erp-tour-spotlight", "erp-tour-popover", "prefers-reduced-motion"},
		"/js/guided-tour.js":   {"window.ERPGuidedTour", "ArrowRight", "Escape"},
		"/js/map-engine.js":    {"renderCompositeLocations", "forecastPins", "devicePins"},
		"/js/charts.js":        {"ensurePulseTicker", "axisAnim", "deltaCallout", "prefersReducedMotion"},
		"/js/app.js":           {"renderCompositeBuilderMap", "applyRowMotion", "table-updates-pill", "tourGuideBtn"},
		"/js/module-view.js":   {"renderCompositeMap", "renderCompositeComparison", "computeCompareDeviation", "applyStandaloneRowMotion", "standaloneTourBtn"},
		"/css/app.css":         {"row-is-new", "new-row-dot", "table-updates-pill", "btn-has-updates", "compare-builder-bar"},
	} {
		body := fetch(p)
		for _, tok := range tokens {
			if !strings.Contains(body, tok) {
				t.Fatalf("%s missing expected token %q", p, tok)
			}
		}
		lower := strings.ToLower(body)
		for _, forbidden := range []string{"onclick=", "onchange="} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s must not contain inline handler %q", p, forbidden)
			}
		}
	}
}
