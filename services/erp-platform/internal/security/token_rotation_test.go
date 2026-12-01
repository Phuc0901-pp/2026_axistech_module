package security

import (
	"strings"
	"testing"
	"time"
)

func TestPhase2_TokenRotationLifecycleAndRejection(t *testing.T) {
	codec := NewResourceTokenCodec("tbsgagtech-master-secret")

	pol := codec.GetPolicy()
	if pol.Generation != 1 || pol.TTLDays != 7 || !pol.AutoRotateEnabled || pol.NextRotationUTC == nil {
		t.Fatalf("unexpected initial policy: %+v", pol)
	}

	var savedPolicies int
	var savedEvents int
	codec.SetPersistenceHooks(
		func(_ TokenPolicyState) error { savedPolicies++; return nil },
		func(_ TokenRotationEvent) error { savedEvents++; return nil },
	)

	devTokGen1, err := codec.EncodeDeviceToken("p1", "d1")
	if err != nil {
		t.Fatalf("EncodeDeviceToken gen1 failed: %v", err)
	}
	fcTokGen1, err := codec.EncodeForecastToken("p1", 11.6901, 106.8495)
	if err != nil {
		t.Fatalf("EncodeForecastToken gen1 failed: %v", err)
	}

	// Manual rotation bumps generation to 2 and invalidates Gen 1 tokens.
	newPol, ev := codec.RotateManual("admin@tanbaocorp.vn", "Security audit reset")
	if newPol.Generation != 2 || ev.Generation != 2 || ev.TriggerType != "MANUAL" || newPol.RotationSalt == "" {
		t.Fatalf("unexpected rotated state: pol=%+v ev=%+v", newPol, ev)
	}
	if savedPolicies != 1 || savedEvents != 1 {
		t.Fatalf("expected persistence hooks called once, got pol=%d ev=%d", savedPolicies, savedEvents)
	}

	if _, _, err := codec.DecodeDeviceToken(devTokGen1); err == nil || !strings.Contains(err.Error(), "expired or rotated") {
		t.Fatalf("expected rotated error for old device token, got %v", err)
	}
	if _, _, _, err := codec.DecodeForecastToken(fcTokGen1); err == nil || !strings.Contains(err.Error(), "expired or rotated") {
		t.Fatalf("expected rotated error for old forecast token, got %v", err)
	}

	devTokGen2, err := codec.EncodeDeviceToken("p1", "d1")
	if err != nil {
		t.Fatalf("EncodeDeviceToken gen2 failed: %v", err)
	}
	if devTokGen2 == devTokGen1 {
		t.Fatal("expected rotated token to differ from gen 1 token")
	}
	if pid, did, err := codec.DecodeDeviceToken(devTokGen2); err != nil || pid != "p1" || did != "d1" {
		t.Fatalf("DecodeDeviceToken gen2 failed: pid=%q did=%q err=%v", pid, did, err)
	}

	// Disabling auto-rotation with TTL=0 clears NextRotationUTC.
	offPol := codec.UpdatePolicy(0, false, "admin@tanbaocorp.vn")
	if offPol.NextRotationUTC != nil || offPol.AutoRotateEnabled || offPol.TTLDays != 0 {
		t.Fatalf("expected nil NextRotationUTC when disabled, got %+v", offPol)
	}
	if rotated, _, _ := codec.CheckAndAutoRotate(time.Now().UTC().Add(30 * 24 * time.Hour)); rotated {
		t.Fatal("should not auto-rotate when disabled")
	}

	// Enable 3-day TTL and trigger CheckAndAutoRotate in the future.
	onPol := codec.UpdatePolicy(3, true, "admin@tanbaocorp.vn")
	if onPol.NextRotationUTC == nil {
		t.Fatal("expected NextRotationUTC when auto-rotation enabled")
	}
	rotated, autoPol, autoEv := codec.CheckAndAutoRotate(onPol.NextRotationUTC.Add(time.Minute))
	if !rotated || autoEv == nil || autoPol.Generation != 3 || autoEv.TriggerType != "AUTO_TTL" {
		t.Fatalf("expected AUTO_TTL rotation to gen 3, got rotated=%v pol=%+v ev=%+v", rotated, autoPol, autoEv)
	}

	// Reload state into a fresh codec and verify Gen 3 token still decodes.
	devTokGen3, err := codec.EncodeDeviceToken("p1", "d1")
	if err != nil {
		t.Fatalf("EncodeDeviceToken gen3 failed: %v", err)
	}
	fresh := NewResourceTokenCodec("tbsgagtech-master-secret")
	fresh.LoadState(codec.GetPolicy(), codec.ListHistory())
	if pid, did, err := fresh.DecodeDeviceToken(devTokGen3); err != nil || pid != "p1" || did != "d1" {
		t.Fatalf("LoadState token verification failed: pid=%q did=%q err=%v", pid, did, err)
	}
}
