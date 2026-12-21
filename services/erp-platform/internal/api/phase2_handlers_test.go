package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func TestPhase2_TokenGovernanceAccessSummaryDailyReportAndSessionBypass(t *testing.T) {
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "phase2-init"); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(svc, store, hub, log)
	if err := h.auth.RegisterUser("phase2admin@tanbaocorp.vn", "Phase2 Admin", "ADMIN", "AdminPass!2026"); err != nil {
		t.Fatal(err)
	}
	router := NewRouterWithOptions(h, log, RouterSecurityOptions{
		RateLimitRPM:  300,
		RequireAPIKey: true,
		APIKey:        "internal-mutation-secret",
	})

	// 1. Unauthenticated POST mutation must fail 401 when RequireAPIKey=true
	noAuthRec := httptest.NewRecorder()
	router.ServeHTTP(noAuthRec, httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"test"}`)))
	if noAuthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without API key or session cookie, got %d", noAuthRec.Code)
	}

	// 2. Login to acquire session cookie
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"phase2admin@tanbaocorp.vn","password":"AdminPass!2026"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}

	// 3. Fetch module catalog and hit standalone page + data API to record access
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.AddCookie(cookies[0])
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices []struct {
			Token  string `json:"token"`
			UIURL  string `json:"ui_url"`
			APIURL string `json:"api_url"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil || len(cat.Devices) == 0 {
		t.Fatalf("unexpected catalog: %s", catRec.Body.String())
	}

	pageReq := httptest.NewRequest(http.MethodGet, cat.Devices[0].UIURL, nil)
	pageReq.Header.Set("X-Device-MAC", "aa:bb:cc:11:22:33")
	pageReq.Header.Set("X-Forwarded-For", "198.51.100.25")
	pageRec := httptest.NewRecorder()
	router.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("standalone page failed: %d", pageRec.Code)
	}

	dataReq := httptest.NewRequest(http.MethodGet, cat.Devices[0].APIURL, nil)
	dataReq.Header.Set("X-Device-MAC", "aa:bb:cc:11:22:33")
	dataReq.Header.Set("X-Forwarded-For", "198.51.100.25")
	dataRec := httptest.NewRecorder()
	router.ServeHTTP(dataRec, dataReq)
	if dataRec.Code != http.StatusOK {
		t.Fatalf("device API failed: %d", dataRec.Code)
	}

	// 4. Verify access summary captured both API_PAGE and API_DATA
	sumReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil)
	sumReq.AddCookie(cookies[0])
	sumRec := httptest.NewRecorder()
	router.ServeHTTP(sumRec, sumReq)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("access summary failed: %d", sumRec.Code)
	}
	var sum service.AccessSummary
	if err := json.Unmarshal(sumRec.Body.Bytes(), &sum); err != nil {
		t.Fatal(err)
	}
	if sum.TotalHits != 2 || sum.PageHits != 1 || sum.APIHits != 1 || sum.MACKnownDevices != 1 {
		t.Fatalf("unexpected access summary: %+v", sum)
	}

	// 5. Update token policy using session cookie (without X-API-Key!)
	polReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/policy", strings.NewReader(`{"ttl_days":14,"auto_rotate_enabled":true}`))
	polReq.Header.Set("Content-Type", "application/json")
	polReq.AddCookie(cookies[0])
	polRec := httptest.NewRecorder()
	router.ServeHTTP(polRec, polReq)
	if polRec.Code != http.StatusOK || !strings.Contains(polRec.Body.String(), `"ttl_days":14`) {
		t.Fatalf("POST /api/erp/v1/tokens/policy failed: %d %s", polRec.Code, polRec.Body.String())
	}

	// 6. Rotate token manually using session cookie -> invalidates old device token
	rotReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/tokens/rotate", strings.NewReader(`{"reason":"Phase 2 security reset"}`))
	rotReq.Header.Set("Content-Type", "application/json")
	rotReq.AddCookie(cookies[0])
	rotRec := httptest.NewRecorder()
	router.ServeHTTP(rotRec, rotReq)
	if rotRec.Code != http.StatusOK || !strings.Contains(rotRec.Body.String(), `"generation":2`) {
		t.Fatalf("POST /api/erp/v1/tokens/rotate failed: %d %s", rotRec.Code, rotRec.Body.String())
	}

	// Old token must now be rejected with 400 and tracked as denied hit
	oldRec := httptest.NewRecorder()
	router.ServeHTTP(oldRec, httptest.NewRequest(http.MethodGet, cat.Devices[0].APIURL, nil))
	if oldRec.Code != http.StatusBadRequest || !strings.Contains(oldRec.Body.String(), "expired or rotated") {
		t.Fatalf("expected old token rejection after rotation, got %d %s", oldRec.Code, oldRec.Body.String())
	}

	// 7. GET /api/erp/v1/tokens/policy returns Gen 2 and history
	getPolReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/tokens/policy", nil)
	getPolReq.AddCookie(cookies[0])
	getPolRec := httptest.NewRecorder()
	router.ServeHTTP(getPolRec, getPolReq)
	if getPolRec.Code != http.StatusOK || !strings.Contains(getPolRec.Body.String(), `"generation":2`) {
		t.Fatalf("GET /api/erp/v1/tokens/policy failed: %d %s", getPolRec.Code, getPolRec.Body.String())
	}

	// 8. Trigger daily report preview via session cookie & inspect GET /api/erp/v1/reports/daily
	repPostReq := httptest.NewRequest(http.MethodPost, "/api/erp/v1/reports/send-now", nil)
	repPostReq.AddCookie(cookies[0])
	repPostRec := httptest.NewRecorder()
	router.ServeHTTP(repPostRec, repPostReq)
	if repPostRec.Code != http.StatusOK || !strings.Contains(repPostRec.Body.String(), `"DRY_RUN_PREVIEW"`) {
		t.Fatalf("POST /api/erp/v1/reports/send-now failed: %d %s", repPostRec.Code, repPostRec.Body.String())
	}

	repGetReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/reports/daily", nil)
	repGetReq.AddCookie(cookies[0])
	repGetRec := httptest.NewRecorder()
	router.ServeHTTP(repGetRec, repGetReq)
	if repGetRec.Code != http.StatusOK || !strings.Contains(repGetRec.Body.String(), `"07:00 UTC+7"`) || !strings.Contains(repGetRec.Body.String(), `"phphuc0539@gmail.com"`) {
		t.Fatalf("GET /api/erp/v1/reports/daily failed: %d %s", repGetRec.Code, repGetRec.Body.String())
	}

	// 9. Verify audit trail recorded Phase 2 governance actions and hash chain stays valid
	if !store.VerifyAuditChain() {
		t.Fatal("audit chain integrity broken after Phase 2 actions")
	}
	entries := store.ListAudit(50)
	var seenPolicy, seenRotate, seenReport bool
	for _, e := range entries {
		switch e.Action {
		case "TOKEN_POLICY_UPDATED":
			seenPolicy = true
		case "TOKEN_ROTATED_MANUAL":
			seenRotate = true
		case "DAILY_REPORT_TRIGGERED":
			seenReport = true
		}
	}
	if !seenPolicy || !seenRotate || !seenReport {
		t.Fatalf("missing Phase 2 audit entries: policy=%v rotate=%v report=%v", seenPolicy, seenRotate, seenReport)
	}
}

func setupSeededAccessHandlerRouter(t *testing.T, deviceCount, logCount int) (http.Handler, *Handler, service.AccessSummary) {
	t.Helper()
	store, _ := repository.NewStore("")
	hub := realtime.NewHub(8)
	log := logger.NewJSONLogger(io.Discard, "INFO")
	svc := service.NewERPService(store, &apiTestBridge{}, hub, log)
	if err := svc.SyncOnce(context.Background(), "access-pagination-init"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc, store, hub, log)
	base := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)

	devices := make([]domain.AccessDeviceRecord, 0, deviceCount)
	var expTotal, expPage, expAPI, expDenied int64
	var expMACKnown int
	for i := 0; i < deviceCount; i++ {
		pHits := int64(1 + (i % 2))
		aHits := int64(2 + (i % 3))
		dHits := int64(0)
		if i%4 == 0 {
			dHits = 1
		}
		mac := ""
		macSrc := "INTERNET_FINGERPRINT"
		key := fmt.Sprintf("fp:FP-%012d", i)
		if i%2 == 0 {
			mac = fmt.Sprintf("AA:BB:CC:11:%02X:%02X", i/256, i%256)
			macSrc = "HEADER_X_DEVICE_MAC"
			key = "mac:" + mac
			expMACKnown++
		}
		devices = append(devices, domain.AccessDeviceRecord{
			DeviceKey:         key,
			MACAddress:        mac,
			MACSource:         macSrc,
			DeviceFingerprint: fmt.Sprintf("FP-%012d", i),
			ClientIP:          fmt.Sprintf("203.0.113.%d", (i%200)+1),
			UserAgent:         "Mozilla/5.0",
			DeviceLabel:       "Windows · Chrome",
			AccessCount:       pHits + aHits,
			PageHits:          pHits,
			APIHits:           aHits,
			DeniedHits:        dHits,
			LastResource:      fmt.Sprintf("Device-%02d", i),
			LastResourceType:  "API_DATA",
			FirstSeenUTC:      base.Add(-time.Hour),
			LastSeenUTC:       base.Add(time.Duration(i) * time.Minute),
		})
		expTotal += pHits + aHits
		expPage += pHits
		expAPI += aHits
		expDenied += dHits
	}

	logs := make([]domain.AccessLogRecord, 0, logCount)
	for i := 0; i < logCount; i++ {
		resType := "API_DATA"
		if i%3 == 0 {
			resType = "API_PAGE"
		}
		status := http.StatusOK
		if i%9 == 0 {
			status = http.StatusBadRequest
		}
		logs = append(logs, domain.AccessLogRecord{
			ID:                fmt.Sprintf("log-%03d", i),
			DeviceKey:         fmt.Sprintf("fp:FP-%012d", i%max(1, deviceCount)),
			DeviceFingerprint: fmt.Sprintf("FP-%012d", i%max(1, deviceCount)),
			ClientIP:          fmt.Sprintf("198.51.100.%d", (i%200)+1),
			DeviceLabel:       "API Client",
			ResourceType:      resType,
			ResourcePath:      fmt.Sprintf("/api/tbsgagtech/v1/modules/devices/dev_%03d", i),
			ResourceName:      fmt.Sprintf("Station-%03d", i),
			TokenGeneration:   1,
			HTTPStatus:        status,
			AccessedAtUTC:     base.Add(time.Duration(i) * time.Second),
		})
	}

	h.access.LoadState(devices, logs)
	router := NewRouter(h, log)
	wantKPI := service.AccessSummary{
		TotalHits:       expTotal,
		PageHits:        expPage,
		APIHits:         expAPI,
		DeniedHits:      expDenied,
		UniqueDevices:   deviceCount,
		MACKnownDevices: expMACKnown,
	}
	return router, h, wantKPI
}

func TestPhase2_AccessSummaryPaginationHTTP(t *testing.T) {
	router, _, wantKPI := setupSeededAccessHandlerRouter(t, 23, 75)

	assertKPI := func(ctx string, got service.AccessSummary) {
		t.Helper()
		if got.TotalHits != wantKPI.TotalHits ||
			got.PageHits != wantKPI.PageHits ||
			got.APIHits != wantKPI.APIHits ||
			got.DeniedHits != wantKPI.DeniedHits ||
			got.UniqueDevices != wantKPI.UniqueDevices ||
			got.MACKnownDevices != wantKPI.MACKnownDevices {
			t.Fatalf("%s: KPI mismatch got=%+v want=%+v", ctx, got, wantKPI)
		}
	}

	// 1. Default pagination -> 10 devices, 10 logs, full pagination metadata, security headers intact
	recDef := httptest.NewRecorder()
	router.ServeHTTP(recDef, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
	if recDef.Code != http.StatusOK {
		t.Fatalf("GET /api/erp/v1/access/summary expected 200, got %d: %s", recDef.Code, recDef.Body.String())
	}
	if recDef.Header().Get("X-Content-Type-Options") != "nosniff" || recDef.Header().Get("X-Frame-Options") != "DENY" || recDef.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("missing security headers on access summary: %v", recDef.Header())
	}
	var sumDef service.AccessSummary
	if err := json.Unmarshal(recDef.Body.Bytes(), &sumDef); err != nil {
		t.Fatal(err)
	}
	if len(sumDef.Devices) != 10 || len(sumDef.RecentLogs) != 10 {
		t.Fatalf("expected 10 devices and 10 logs by default, got %d / %d", len(sumDef.Devices), len(sumDef.RecentLogs))
	}
	if sumDef.DevicesPagination != (domain.PaginationMeta{Page: 1, PageSize: 10, TotalCount: 23, TotalPages: 3}) {
		t.Fatalf("unexpected default devices_pagination: %+v", sumDef.DevicesPagination)
	}
	if sumDef.LogsPagination != (domain.PaginationMeta{Page: 1, PageSize: 10, TotalCount: 75, TotalPages: 8}) {
		t.Fatalf("unexpected default logs_pagination: %+v", sumDef.LogsPagination)
	}
	if sumDef.Devices[0].LastResource != "Device-22" || sumDef.RecentLogs[0].ID != "log-074" {
		t.Fatalf("expected newest records first, got dev=%s log=%s", sumDef.Devices[0].LastResource, sumDef.RecentLogs[0].ID)
	}
	assertKPI("default", sumDef)

	// 2. Explicit independent devices_page / logs_page / page_size + >60 logs reachable check
	recIndep := httptest.NewRecorder()
	router.ServeHTTP(recIndep, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary?devices_page=3&devices_page_size=10&logs_page=8&logs_page_size=10", nil))
	if recIndep.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recIndep.Code)
	}
	var sumIndep service.AccessSummary
	if err := json.Unmarshal(recIndep.Body.Bytes(), &sumIndep); err != nil {
		t.Fatal(err)
	}
	if len(sumIndep.Devices) != 3 || sumIndep.Devices[0].LastResource != "Device-02" || sumIndep.Devices[2].LastResource != "Device-00" {
		t.Fatalf("unexpected devices partial last page: %+v", sumIndep.Devices)
	}
	if len(sumIndep.RecentLogs) != 5 || sumIndep.RecentLogs[0].ID != "log-004" || sumIndep.RecentLogs[4].ID != "log-000" {
		t.Fatalf("unexpected logs partial last page 8 (>60 reachable): %+v", sumIndep.RecentLogs)
	}
	assertKPI("partial-last", sumIndep)

	// 3. Fallback page & page_size aliases (plus explicit override precedence)
	recAlias := httptest.NewRecorder()
	router.ServeHTTP(recAlias, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary?page=2&page_size=5&logs_page=4", nil))
	if recAlias.Code != http.StatusOK {
		t.Fatalf("expected 200 for alias query, got %d", recAlias.Code)
	}
	var sumAlias service.AccessSummary
	if err := json.Unmarshal(recAlias.Body.Bytes(), &sumAlias); err != nil {
		t.Fatal(err)
	}
	if sumAlias.DevicesPagination != (domain.PaginationMeta{Page: 2, PageSize: 5, TotalCount: 23, TotalPages: 5}) {
		t.Fatalf("unexpected alias devices_pagination: %+v", sumAlias.DevicesPagination)
	}
	if sumAlias.LogsPagination != (domain.PaginationMeta{Page: 4, PageSize: 5, TotalCount: 75, TotalPages: 15}) {
		t.Fatalf("unexpected alias logs_pagination: %+v", sumAlias.LogsPagination)
	}
	if len(sumAlias.Devices) != 5 || len(sumAlias.RecentLogs) != 5 {
		t.Fatalf("expected 5 items per page for page_size=5, got %d / %d", len(sumAlias.Devices), len(sumAlias.RecentLogs))
	}
	assertKPI("alias", sumAlias)

	// 4. Invalid & oversized query params (page=0, page=-3, page_size=abc, page_size=500 clamped to 100)
	recInv1 := httptest.NewRecorder()
	router.ServeHTTP(recInv1, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary?page=0&page_size=abc", nil))
	if recInv1.Code != http.StatusOK {
		t.Fatalf("expected 200 on invalid page/page_size fallback, got %d", recInv1.Code)
	}
	var sumInv1 service.AccessSummary
	if err := json.Unmarshal(recInv1.Body.Bytes(), &sumInv1); err != nil {
		t.Fatal(err)
	}
	if sumInv1.DevicesPagination.Page != 1 || sumInv1.DevicesPagination.PageSize != 10 || sumInv1.LogsPagination.Page != 1 || sumInv1.LogsPagination.PageSize != 10 {
		t.Fatalf("expected fallback (1,10), got dev=%+v log=%+v", sumInv1.DevicesPagination, sumInv1.LogsPagination)
	}

	recInv2 := httptest.NewRecorder()
	router.ServeHTTP(recInv2, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary?devices_page=-3&devices_page_size=500&logs_page=abc&logs_page_size=-5", nil))
	if recInv2.Code != http.StatusOK {
		t.Fatalf("expected 200 on clamped/negative params, got %d", recInv2.Code)
	}
	var sumInv2 service.AccessSummary
	if err := json.Unmarshal(recInv2.Body.Bytes(), &sumInv2); err != nil {
		t.Fatal(err)
	}
	if sumInv2.DevicesPagination != (domain.PaginationMeta{Page: 1, PageSize: 100, TotalCount: 23, TotalPages: 1}) || len(sumInv2.Devices) != 23 {
		t.Fatalf("expected devices clamped to page=1 page_size=100 (23 items), got meta=%+v len=%d", sumInv2.DevicesPagination, len(sumInv2.Devices))
	}
	if sumInv2.LogsPagination != (domain.PaginationMeta{Page: 1, PageSize: 10, TotalCount: 75, TotalPages: 8}) || len(sumInv2.RecentLogs) != 10 {
		t.Fatalf("expected logs normalized to page=1 page_size=10, got meta=%+v len=%d", sumInv2.LogsPagination, len(sumInv2.RecentLogs))
	}

	// 5. Out-of-range raw JSON serialization check (never null!) + KPI invariance
	recOOR := httptest.NewRecorder()
	router.ServeHTTP(recOOR, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary?devices_page=99&logs_page=99", nil))
	if recOOR.Code != http.StatusOK {
		t.Fatalf("expected 200 for out-of-range summary, got %d", recOOR.Code)
	}
	rawOOR := recOOR.Body.String()
	if !strings.Contains(rawOOR, `"devices":[]`) || !strings.Contains(rawOOR, `"recent_logs":[]`) {
		t.Fatalf("out-of-range JSON must serialize empty arrays, got: %s", rawOOR)
	}
	if strings.Contains(rawOOR, `"devices":null`) || strings.Contains(rawOOR, `"recent_logs":null`) {
		t.Fatalf("out-of-range JSON must never contain null arrays: %s", rawOOR)
	}
	var sumOOR service.AccessSummary
	if err := json.Unmarshal(recOOR.Body.Bytes(), &sumOOR); err != nil {
		t.Fatal(err)
	}
	assertKPI("out-of-range", sumOOR)

	// 6. Empty tracker raw JSON serialization check
	emptyRouter, _, _ := setupSeededAccessHandlerRouter(t, 0, 0)
	recEmpty := httptest.NewRecorder()
	emptyRouter.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("expected 200 for empty summary, got %d", recEmpty.Code)
	}
	rawEmpty := recEmpty.Body.String()
	if !strings.Contains(rawEmpty, `"devices":[]`) || !strings.Contains(rawEmpty, `"recent_logs":[]`) {
		t.Fatalf("empty JSON must serialize empty arrays, got: %s", rawEmpty)
	}
	var sumEmpty service.AccessSummary
	if err := json.Unmarshal(recEmpty.Body.Bytes(), &sumEmpty); err != nil {
		t.Fatal(err)
	}
	if sumEmpty.DevicesPagination.TotalCount != 0 || sumEmpty.DevicesPagination.TotalPages != 0 || sumEmpty.LogsPagination.TotalCount != 0 || sumEmpty.LogsPagination.TotalPages != 0 {
		t.Fatalf("expected 0 totals on empty tracker, got dev=%+v log=%+v", sumEmpty.DevicesPagination, sumEmpty.LogsPagination)
	}
}

func TestPhase2_AccessDevicesAndLogsEndpointsHTTP(t *testing.T) {
	router, _, _ := setupSeededAccessHandlerRouter(t, 23, 75)

	type devResp struct {
		Devices    []domain.AccessDeviceRecord `json:"devices"`
		Pagination domain.PaginationMeta       `json:"pagination"`
	}
	type logResp struct {
		Logs       []domain.AccessLogRecord `json:"logs"`
		Pagination domain.PaginationMeta    `json:"pagination"`
	}

	// GET /api/erp/v1/access/devices: default, middle, partial last, out-of-range, clamped
	recD1 := httptest.NewRecorder()
	router.ServeHTTP(recD1, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/devices", nil))
	if recD1.Code != http.StatusOK {
		t.Fatalf("GET /api/erp/v1/access/devices expected 200, got %d", recD1.Code)
	}
	var d1 devResp
	if err := json.Unmarshal(recD1.Body.Bytes(), &d1); err != nil {
		t.Fatal(err)
	}
	if len(d1.Devices) != 10 || d1.Pagination != (domain.PaginationMeta{Page: 1, PageSize: 10, TotalCount: 23, TotalPages: 3}) {
		t.Fatalf("unexpected devices page 1: len=%d meta=%+v", len(d1.Devices), d1.Pagination)
	}

	recD2 := httptest.NewRecorder()
	router.ServeHTTP(recD2, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/devices?page=2", nil))
	var d2 devResp
	if err := json.Unmarshal(recD2.Body.Bytes(), &d2); err != nil {
		t.Fatal(err)
	}
	if len(d2.Devices) != 10 || d2.Devices[0].LastResource != "Device-12" || d2.Devices[9].LastResource != "Device-03" {
		t.Fatalf("unexpected devices page 2: len=%d", len(d2.Devices))
	}

	recD3 := httptest.NewRecorder()
	router.ServeHTTP(recD3, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/devices?page=3", nil))
	var d3 devResp
	if err := json.Unmarshal(recD3.Body.Bytes(), &d3); err != nil {
		t.Fatal(err)
	}
	if len(d3.Devices) != 3 || d3.Devices[0].LastResource != "Device-02" || d3.Devices[2].LastResource != "Device-00" {
		t.Fatalf("unexpected devices partial last page 3: %+v", d3.Devices)
	}

	recDOOR := httptest.NewRecorder()
	router.ServeHTTP(recDOOR, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/devices?page=99", nil))
	if !strings.Contains(recDOOR.Body.String(), `"devices":[]`) {
		t.Fatalf("expected non-null empty devices array on out-of-range page: %s", recDOOR.Body.String())
	}
	var dOOR devResp
	if err := json.Unmarshal(recDOOR.Body.Bytes(), &dOOR); err != nil {
		t.Fatal(err)
	}
	if dOOR.Pagination != (domain.PaginationMeta{Page: 99, PageSize: 10, TotalCount: 23, TotalPages: 3}) {
		t.Fatalf("unexpected out-of-range devices pagination: %+v", dOOR.Pagination)
	}

	// GET /api/erp/v1/access/logs: default, middle, page 7 (>60), partial last (page 8), out-of-range, clamped
	recL1 := httptest.NewRecorder()
	router.ServeHTTP(recL1, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/logs", nil))
	if recL1.Code != http.StatusOK {
		t.Fatalf("GET /api/erp/v1/access/logs expected 200, got %d", recL1.Code)
	}
	var l1 logResp
	if err := json.Unmarshal(recL1.Body.Bytes(), &l1); err != nil {
		t.Fatal(err)
	}
	if len(l1.Logs) != 10 || l1.Pagination != (domain.PaginationMeta{Page: 1, PageSize: 10, TotalCount: 75, TotalPages: 8}) {
		t.Fatalf("unexpected logs page 1: len=%d meta=%+v", len(l1.Logs), l1.Pagination)
	}

	recL7 := httptest.NewRecorder()
	router.ServeHTTP(recL7, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/logs?page=7", nil))
	var l7 logResp
	if err := json.Unmarshal(recL7.Body.Bytes(), &l7); err != nil {
		t.Fatal(err)
	}
	if len(l7.Logs) != 10 || l7.Logs[0].ID != "log-014" || l7.Logs[9].ID != "log-005" {
		t.Fatalf("unexpected logs page 7: %+v", l7.Logs)
	}

	recL8 := httptest.NewRecorder()
	router.ServeHTTP(recL8, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/logs?page=8", nil))
	var l8 logResp
	if err := json.Unmarshal(recL8.Body.Bytes(), &l8); err != nil {
		t.Fatal(err)
	}
	if len(l8.Logs) != 5 || l8.Logs[0].ID != "log-004" || l8.Logs[4].ID != "log-000" {
		t.Fatalf("unexpected logs partial last page 8: %+v", l8.Logs)
	}

	recLOOR := httptest.NewRecorder()
	router.ServeHTTP(recLOOR, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/logs?page=99", nil))
	if !strings.Contains(recLOOR.Body.String(), `"logs":[]`) {
		t.Fatalf("expected non-null empty logs array on out-of-range page: %s", recLOOR.Body.String())
	}

	recLClamp := httptest.NewRecorder()
	router.ServeHTTP(recLClamp, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/logs?page=0&page_size=500", nil))
	var lClamp logResp
	if err := json.Unmarshal(recLClamp.Body.Bytes(), &lClamp); err != nil {
		t.Fatal(err)
	}
	if lClamp.Pagination != (domain.PaginationMeta{Page: 1, PageSize: 100, TotalCount: 75, TotalPages: 1}) || len(lClamp.Logs) != 75 {
		t.Fatalf("expected logs clamped to page=1 page_size=100 (75 items), got meta=%+v len=%d", lClamp.Pagination, len(lClamp.Logs))
	}

	// Empty tracker on both resource endpoints
	emptyRouter, _, _ := setupSeededAccessHandlerRouter(t, 0, 0)
	recED := httptest.NewRecorder()
	emptyRouter.ServeHTTP(recED, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/devices", nil))
	if !strings.Contains(recED.Body.String(), `"devices":[]`) || !strings.Contains(recED.Body.String(), `"total_count":0`) {
		t.Fatalf("unexpected empty /access/devices response: %s", recED.Body.String())
	}
	recEL := httptest.NewRecorder()
	emptyRouter.ServeHTTP(recEL, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/logs", nil))
	if !strings.Contains(recEL.Body.String(), `"logs":[]`) || !strings.Contains(recEL.Body.String(), `"total_count":0`) {
		t.Fatalf("unexpected empty /access/logs response: %s", recEL.Body.String())
	}
}
