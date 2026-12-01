package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil))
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
	sumRec := httptest.NewRecorder()
	router.ServeHTTP(sumRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/access/summary", nil))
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
	getPolRec := httptest.NewRecorder()
	router.ServeHTTP(getPolRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/tokens/policy", nil))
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

	repGetRec := httptest.NewRecorder()
	router.ServeHTTP(repGetRec, httptest.NewRequest(http.MethodGet, "/api/erp/v1/reports/daily", nil))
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
