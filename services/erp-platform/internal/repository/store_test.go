package repository

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

func TestGUT010_TelemetryDeduplication(t *testing.T) {
	store, err := NewStore("")
	if err != nil {
		t.Fatal(err)
	}
	v := 29.5
	ts := time.Date(2026, 11, 26, 7, 0, 0, 0, time.UTC)
	snap := []domain.DeviceSnapshot{{
		DeviceID: "d1",
		Status:   "LIVE",
		Readings: []domain.TelemetryReading{{
			DeviceID: "d1", Metric: "temperature", Value: &v, Unit: "°C", TimestampUTC: ts,
		}},
	}}
	n1 := store.SaveProjectData("p1", nil, snap, nil, nil, nil, nil, nil, nil, nil)
	n2 := store.SaveProjectData("p1", nil, snap, nil, nil, nil, nil, nil, nil, nil)
	if n1 != 1 || n2 != 0 {
		t.Fatalf("expected first insert 1 and duplicate 0, got %d and %d", n1, n2)
	}
	if len(store.GetReadings("p1", "d1")) != 1 {
		t.Fatal("expected exactly 1 deduplicated reading")
	}
}

func TestGUT011_ThreadSafeConcurrentReadWrite(t *testing.T) {
	store, _ := NewStore("")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			store.SaveProjects([]domain.Project{{ID: "p1", Name: "Proj"}})
			store.AppendAudit(domain.AuditEntry{ID: string(rune('a' + idx)), Action: "TEST"})
		}(i)
		go func() {
			defer wg.Done()
			_ = store.GetProjects()
			_ = store.ListAudit(10)
		}()
	}
	wg.Wait()
}

func TestGUT012_IncidentUpsertPreservesOperatorStatus(t *testing.T) {
	store, _ := NewStore("")
	pols := []domain.AlertPolicy{{
		ID: "pol-1", ProjectID: "p1", Name: "Wind", EntityID: "d1",
		DeviceName: "Station", Status: "ACTIVE", Priority: "HIGH", MessageTemplate: "Msg 1",
	}}
	store.SaveProjectData("p1", nil, nil, nil, nil, pols, nil, nil, nil, nil)

	inc, ok := store.GetIncident("inc-pol-1")
	if !ok || inc.Status != domain.IncidentOpen {
		t.Fatalf("expected OPEN incident, got %+v", inc)
	}
	inc.Status = domain.IncidentAcknowledged
	_ = store.UpdateIncident(inc)

	// Re-sync same active policy; status must stay ACKNOWLEDGED
	store.SaveProjectData("p1", nil, nil, nil, nil, pols, nil, nil, nil, nil)
	after, _ := store.GetIncident("inc-pol-1")
	if after.Status != domain.IncidentAcknowledged {
		t.Fatalf("expected ACKNOWLEDGED preserved, got %s", after.Status)
	}
}

func TestGUT013_AuditLogOrderAndImmutability(t *testing.T) {
	store, _ := NewStore("")
	store.AppendAudit(domain.AuditEntry{ID: "1", Action: "FIRST"})
	store.AppendAudit(domain.AuditEntry{ID: "2", Action: "SECOND"})
	entries := store.ListAudit(10)
	if len(entries) != 2 || entries[0].Action != "SECOND" || entries[1].Action != "FIRST" {
		t.Fatalf("unexpected audit order: %+v", entries)
	}
}

func TestGUT014_AtomicFilePersistenceAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "erp_state.json")
	s1, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s1.SaveProjects([]domain.Project{{ID: "p-persist", Name: "TANBAOCORP_Demo"}})
	s1.AppendAudit(domain.AuditEntry{ID: "aud-1", Action: "PERSIST_CHECK"})

	s2, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.GetProjects()) != 1 || s2.GetProjects()[0].ID != "p-persist" {
		t.Fatalf("projects did not survive reload: %+v", s2.GetProjects())
	}
	if len(s2.ListAudit(5)) != 1 {
		t.Fatal("audit log did not survive reload")
	}
}

func TestGUT030_ForecastPersistenceAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "erp_forecast_state.json")
	s1, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s1.SaveForecast("p1", &domain.ProjectForecastBundle{
		ProjectID: "p1",
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Days:     []domain.ForecastDay{{Date: "2026-11-26"}},
		},
	})

	s2, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.GetForecast("p1")
	if got == nil || got.MetNorway.Status != "CONNECTED" || len(got.MetNorway.Days) != 1 {
		t.Fatalf("forecast did not survive reload: %+v", got)
	}
}

func TestStore_GovernanceCRUDAndEncryptedPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "erp_gov_state.enc")
	encKey := "test-repo-aead-encryption-key-2026"
	s1, err := NewEncryptedStore(path, encKey)
	if err != nil {
		t.Fatalf("NewEncryptedStore failed: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)

	// 1. Saved Composites CRUD + compare pairs
	cmp := domain.SavedCompositeModule{
		ID:             "cmpcfg-1",
		Title:          "Bundle A",
		Token:          "cmp_token_a",
		DeviceTokens:   []string{"dev_1"},
		ForecastTokens: []string{"fcp_1"},
		DeviceCount:    1,
		ForecastCount:  1,
		APIURL:         "/api/tbsgagtech/v1/modules/composite/cmp_token_a",
		UIURL:          "/tbsgagtech/v1/modules/composite/cmp_token_a",
		EmbedURL:       "/tbsgagtech/v1/modules/composite/cmp_token_a?embed=1",
		CreatedBy:      "admin",
		CreatedAtUTC:   now,
		UpdatedAtUTC:   now,
	}
	s1.UpsertSavedComposite(cmp)
	if _, ok := s1.GetSavedCompositeByToken(""); ok {
		t.Fatal("empty token must not match saved composite")
	}
	gotCmp, ok := s1.GetSavedCompositeByToken("cmp_token_a")
	if !ok || gotCmp.Title != "Bundle A" {
		t.Fatalf("GetSavedCompositeByToken failed: ok=%v got=%+v", ok, gotCmp)
	}
	pairs := []domain.CompositeComparePair{{ID: "p1", SourceA: "dev:dev_1", MetricA: "temperature", SourceB: "fc:fcp_1", MetricB: "temperature"}}
	updated, ok := s1.UpdateSavedCompositeComparePairs("cmp_token_a", pairs)
	if !ok || len(updated.ComparePairs) != 1 || updated.ComparePairs[0].ID != "p1" {
		t.Fatalf("UpdateSavedCompositeComparePairs failed: ok=%v updated=%+v", ok, updated)
	}
	if _, ok := s1.UpdateSavedCompositeComparePairs("cmp_missing", pairs); ok {
		t.Fatal("missing composite token should return false")
	}

	// 2. Alert Thresholds CRUD
	minV, maxV := 15.0, 35.0
	thr := domain.ModuleAlertThreshold{
		ID:           "thr-1",
		ModuleToken:  "dev_1",
		ModuleKind:   "devices",
		ModuleLabel:  "Station A",
		Metric:       "temperature",
		MinValue:     &minV,
		MaxValue:     &maxV,
		Condition:    "out_of_range",
		NotifyEmail:  "ops@tanbaocorp.vn",
		CooldownMin:  30,
		Enabled:      true,
		CreatedAtUTC: now,
		UpdatedAtUTC: now,
	}
	s1.UpsertAlertThreshold(thr)
	s1.MarkThresholdTriggered("thr-1", now)
	if len(s1.ListAlertThresholds("")) != 1 || len(s1.ListAlertThresholds("dev_1")) != 1 || len(s1.ListAlertThresholds("dev_other")) != 0 {
		t.Fatal("unexpected ListAlertThresholds counts")
	}
	if got := s1.ListAlertThresholds("dev_1")[0]; got.TriggerCount != 1 || got.LastTriggeredUTC == nil {
		t.Fatalf("MarkThresholdTriggered did not update rule: %+v", got)
	}

	// 3. Module Users CRUD
	usr := domain.ModuleUserAccount{
		ID:                     "mu-1",
		ModuleToken:            "cmp_token_a",
		ModuleKind:             "composite",
		ModuleLabel:            "Bundle A",
		Email:                  "guest@tanbaocorp.vn",
		FullName:               "Guest User",
		PasswordHash:           "pbkdf2_sha256$100000$aa$bb",
		MustChangePassword:     true,
		Status:                 "PENDING_ACTIVATION",
		ActivationTokenHash:    "hash-abc",
		ActivationExpiresAtUTC: now.Add(24 * time.Hour),
		CreatedAtUTC:           now,
	}
	s1.UpsertModuleUser(usr)
	if _, ok := s1.GetModuleUserByActivationHash(""); ok {
		t.Fatal("empty activation hash must return false")
	}
	if _, ok := s1.GetModuleUserByID("mu-1"); !ok {
		t.Fatal("GetModuleUserByID failed")
	}
	if _, ok := s1.GetModuleUserByModuleAndEmail("cmp_token_a", "guest@tanbaocorp.vn"); !ok {
		t.Fatal("GetModuleUserByModuleAndEmail failed")
	}
	if _, ok := s1.GetModuleUserByActivationHash("hash-abc"); !ok {
		t.Fatal("GetModuleUserByActivationHash failed")
	}

	// 4. Reload encrypted store and confirm all 3 collections persisted intact
	s2, err := NewEncryptedStore(path, encKey)
	if err != nil {
		t.Fatalf("reload NewEncryptedStore failed: %v", err)
	}
	if list := s2.ListSavedComposites(); len(list) != 1 || len(list[0].ComparePairs) != 1 {
		t.Fatalf("saved composites/compare pairs lost on reload: %+v", list)
	}
	if list := s2.ListAlertThresholds("dev_1"); len(list) != 1 || list[0].TriggerCount != 1 {
		t.Fatalf("alert thresholds lost on reload: %+v", list)
	}
	if list := s2.ListModuleUsers(); len(list) != 1 || !list[0].MustChangePassword || list[0].Email != "guest@tanbaocorp.vn" {
		t.Fatalf("module users lost on reload: %+v", list)
	}

	// 5. Delete paths
	if !s2.DeleteSavedComposite("cmpcfg-1") || s2.DeleteSavedComposite("cmpcfg-1") {
		t.Fatal("DeleteSavedComposite return mismatch")
	}
	if !s2.DeleteAlertThreshold("thr-1") || s2.DeleteAlertThreshold("thr-1") {
		t.Fatal("DeleteAlertThreshold return mismatch")
	}
	if !s2.DeleteModuleUser("mu-1") || s2.DeleteModuleUser("mu-1") {
		t.Fatal("DeleteModuleUser return mismatch")
	}
}

func TestPostgresMirror_HelpersAndNilSafety(t *testing.T) {
	ctx := context.Background()
	var nilMirror *PostgresMirror
	nilMirror.Close()
	if nilMirror.Healthy(ctx) {
		t.Fatal("nil mirror must report unhealthy")
	}
	if err := nilMirror.ensureGovernanceTables(ctx); err != nil {
		t.Fatalf("nil ensureGovernanceTables must be no-op, got %v", err)
	}
	if err := nilMirror.SyncSnapshot(ctx, persistedSnapshot{}); err != nil {
		t.Fatalf("nil SyncSnapshot must be no-op, got %v", err)
	}
	if u, err := nilMirror.FindUserByEmail(ctx, "a@b.com"); err != nil || u != nil {
		t.Fatalf("nil FindUserByEmail unexpected: %v %v", u, err)
	}
	nilMirror.RecordUserLogin(ctx, "a@b.com", true)
	if err := nilMirror.SaveTokenPolicy(ctx, security.TokenPolicyState{}); err != nil {
		t.Fatalf("nil SaveTokenPolicy unexpected: %v", err)
	}
	if err := nilMirror.InsertTokenRotationHistory(ctx, security.TokenRotationEvent{}); err != nil {
		t.Fatalf("nil InsertTokenRotationHistory unexpected: %v", err)
	}
	if err := nilMirror.UpsertAPIAccessDevice(ctx, domain.AccessDeviceRecord{}); err != nil {
		t.Fatalf("nil UpsertAPIAccessDevice unexpected: %v", err)
	}
	if err := nilMirror.InsertAPIAccessLog(ctx, domain.AccessLogRecord{}); err != nil {
		t.Fatalf("nil InsertAPIAccessLog unexpected: %v", err)
	}
	if err := nilMirror.InsertEmailReportLog(ctx, domain.EmailReportRecord{}); err != nil {
		t.Fatalf("nil InsertEmailReportLog unexpected: %v", err)
	}

	if got := sanitizeTimestampPtr(nil); got != nil {
		t.Fatalf("expected nil for nil timestamp, got %v", got)
	}
	epoch := time.Unix(0, 0).UTC()
	if got := sanitizeTimestampPtr(&epoch); got != nil {
		t.Fatalf("expected nil for epoch sentinel, got %v", got)
	}
	valid := time.Date(2026, 12, 21, 8, 0, 0, 0, time.FixedZone("VN", 7*3600))
	if got := sanitizeTimestampPtr(&valid); got == nil || got.Location() != time.UTC {
		t.Fatalf("expected UTC valid timestamp, got %v", got)
	}

	if lat, lon := sanitizeWGS84(nil); lat != nil || lon != nil {
		t.Fatal("expected nil coords for nil input")
	}
	if lat, lon := sanitizeWGS84(&domain.Coordinates{Latitude: 95, Longitude: 106}); lat != nil || lon != nil {
		t.Fatal("expected nil coords for out-of-range latitude")
	}
	if lat, lon := sanitizeWGS84(&domain.Coordinates{Latitude: 11.69, Longitude: 106.84}); lat == nil || lon == nil || *lat != 11.69 || *lon != 106.84 {
		t.Fatalf("unexpected valid coords: %v %v", lat, lon)
	}

	var nilSlice []string
	if string(marshalJSONArray(nilSlice)) != "[]" {
		t.Fatalf("expected [] for nil slice, got %s", string(marshalJSONArray(nilSlice)))
	}
	if string(marshalJSONArray([]string{"a"})) != `["a"]` {
		t.Fatalf("expected [\"a\"], got %s", string(marshalJSONArray([]string{"a"})))
	}
}
