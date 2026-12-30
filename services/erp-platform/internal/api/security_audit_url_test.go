package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

func TestGUT109_SecurityHardeningAuditWindowAndAdminURL(t *testing.T) {
	h, store, router := newGovWaveTestEnv(t)

	// Fetch real tokens from catalog
	catReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/catalog", nil)
	catReq.Header.Set("X-API-Key", "gov-wave-key")
	catRec := httptest.NewRecorder()
	router.ServeHTTP(catRec, catReq)
	var cat struct {
		Devices   []struct{ Token string `json:"token"` } `json:"devices"`
		Forecasts []struct{ Token string `json:"token"` } `json:"forecasts"`
	}
	if err := json.Unmarshal(catRec.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	devTok := cat.Devices[0].Token

	// Create composite token
	cmpReq := httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/composite",
		strings.NewReader(`{"title":"SEC109","device_tokens":["`+devTok+`"],"forecast_tokens":["`+cat.Forecasts[0].Token+`"]}`))
	cmpReq.Header.Set("X-API-Key", "gov-wave-key")
	cmpReq.Header.Set("Content-Type", "application/json")
	cmpRec := httptest.NewRecorder()
	router.ServeHTTP(cmpRec, cmpReq)
	var cmpOut struct{ Token string `json:"token"` }
	_ = json.Unmarshal(cmpRec.Body.Bytes(), &cmpOut)

	// 1. Fake axs_mod_session cookie + fake X-API-Key must be rejected (401) on thresholds & compare-pairs
	for _, tc := range []struct{ path, body string }{
		{"/api/tbsgagtech/v1/modules/thresholds", `{"module_token":"` + devTok + `","metric":"temperature","min_value":10,"max_value":40,"notify_email":"x@y.com"}`},
		{"/api/tbsgagtech/v1/modules/composite/compare-pairs", `{"module_token":"` + cmpOut.Token + `","pairs":[]}`},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("X-API-Key", "fake-forged-key")
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: security.ModuleSessionCookieName, Value: "forged.sig"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("forged auth POST %s want 401, got %d: %s", tc.path, rec.Code, rec.Body.String())
		}
	}

	// 2. Unauthenticated GET /thresholds (without or with module_token) must return 401
	for _, q := range []string{"", "?module_token=" + url.QueryEscape(devTok)} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/thresholds"+q, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauth GET /thresholds%s want 401, got %d", q, rec.Code)
		}
	}

	// 3. Invalid module_token on register returns 400; LOCKED user re-registering returns 403 ACCOUNT_LOCKED
	badTokRec := httptest.NewRecorder()
	router.ServeHTTP(badTokRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register",
		strings.NewReader(`{"module_token":"dev_forged_invalid","full_name":"Bad","email":"bad@tanbaocorp.vn","password":"Password!2026"}`)))
	if badTokRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid module_token register want 400, got %d: %s", badTokRec.Code, badTokRec.Body.String())
	}

	// Register with uppercase email -> verify store preserves exact casing
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register",
		strings.NewReader(`{"module_token":"`+devTok+`","full_name":"Phuc","email":"Phuc0788@gmail.com","password":"Password!2026"}`)))
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register Phuc0788@gmail.com want 201, got %d: %s", regRec.Code, regRec.Body.String())
	}
	users := store.ListModuleUsers()
	if len(users) != 1 || users[0].Email != "Phuc0788@gmail.com" {
		t.Fatalf("store did not preserve typed email casing, got %+v", users)
	}
	// Lock user, then re-registering same email (mixed case) must return 403
	u := users[0]
	u.Status = "LOCKED"
	store.UpsertModuleUser(u)
	lockedRec := httptest.NewRecorder()
	router.ServeHTTP(lockedRec, httptest.NewRequest(http.MethodPost, "/api/tbsgagtech/v1/modules/users/register",
		strings.NewReader(`{"module_token":"`+devTok+`","full_name":"Phuc","email":"phuc0788@gmail.com","password":"Password!2026"}`)))
	if lockedRec.Code != http.StatusForbidden {
		t.Fatalf("LOCKED user re-register want 403, got %d: %s", lockedRec.Code, lockedRec.Body.String())
	}

	// 4. Sliding 1,000-entry audit window stays INTACT and detects tampering
	for i := 0; i < 1050; i++ {
		store.AppendAudit(domain.AuditEntry{
			ID:           fmt.Sprintf("aud-roll-%d", i),
			TimestampUTC: time.Now().UTC(),
			Actor:        "test",
			Action:       "ROLL_CHECK",
		})
	}
	if !store.VerifyAuditChain() {
		t.Fatal("VerifyAuditChain returned false after rolling past 1000 entries")
	}
	// Tampering check on truncated slice
	entries := store.ListAudit(20)
	// ListAudit returns newest-first; reverse to chronological
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	if !security.VerifyAuditChain(entries) {
		t.Fatal("VerifyAuditChain should succeed on a valid contiguous window")
	}
	entries[5].Details = "tampered!"
	if security.VerifyAuditChain(entries) {
		t.Fatal("VerifyAuditChain should fail when a mid-window entry is tampered")
	}

	// 5. Admin URL stability in /js/app.js + admin_preview=1 does not increment access hits
	appRec := httptest.NewRecorder()
	router.ServeHTTP(appRec, httptest.NewRequest(http.MethodGet, "/js/app.js", nil))
	if strings.Contains(appRec.Body.String(), "path = resolveCurrentModuleShare().pageUrl") {
		t.Fatal("syncBrowserUrl must not rewrite Admin URL to module page URL")
	}
	_, before, _, _ := h.access.ListIPAccessSummary(1, 5)
	prevReq := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/composite/"+url.PathEscape(cmpOut.Token)+"?admin_preview=1", nil)
	prevReq.Header.Set("X-API-Key", "gov-wave-key")
	prevRec := httptest.NewRecorder()
	router.ServeHTTP(prevRec, prevReq)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("admin_preview composite GET want 200, got %d", prevRec.Code)
	}
	_, after, _, _ := h.access.ListIPAccessSummary(1, 5)
	if after != before {
		t.Fatalf("admin_preview=1 must not increment access hits (before=%d after=%d)", before, after)
	}

	// 6. SSE endpoint emits X-Accel-Buffering: no for Synology Nginx
	sseCtx, sseCancel := context.WithCancel(context.Background())
	sseCancel()
	sseReq := httptest.NewRequest(http.MethodGet, "/api/erp/v1/events", nil).WithContext(sseCtx)
	sseReq.Header.Set("X-API-Key", "gov-wave-key")
	sseRec := httptest.NewRecorder()
	router.ServeHTTP(sseRec, sseReq)
	if got := sseRec.Header().Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("SSE X-Accel-Buffering = %q, want %q", got, "no")
	}
}
