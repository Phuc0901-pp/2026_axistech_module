package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

func TestPhase2_AccessTrackerHybridMACFingerprintAndARP(t *testing.T) {
	tracker := NewAccessTracker()

	// 1. Header MAC resolution (hyphenated lowercase -> uppercase colon-separated)
	r1 := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_1", nil)
	r1.Header.Set("CF-Connecting-IP", "203.0.113.10")
	r1.Header.Set("X-Device-MAC", "aa-bb-cc-dd-ee-01")
	r1.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15")
	id1 := tracker.ResolveClientIdentity(r1)
	if id1.MACAddress != "AA:BB:CC:DD:EE:01" || id1.MACSource != "HEADER_X_DEVICE_MAC" || id1.DeviceKey != "mac:AA:BB:CC:DD:EE:01" {
		t.Fatalf("unexpected header MAC identity: %+v", id1)
	}
	if id1.DeviceLabel != "iPhone · Safari" {
		t.Fatalf("expected iPhone · Safari, got %q", id1.DeviceLabel)
	}

	// 2. LAN ARP resolution (simulated /proc/net/arp)
	arpFile := filepath.Join(t.TempDir(), "arp")
	arpData := "IP address       HW type     Flags       HW address            Mask     Device\n" +
		"192.168.1.50     0x1         0x2         00:00:00:00:00:00     *        eth0\n" +
		"192.168.1.77     0x1         0x2         12:34:56:78:9a:bc     *        eth0\n"
	if err := os.WriteFile(arpFile, []byte(arpData), 0o600); err != nil {
		t.Fatal(err)
	}
	tracker.arpFilePath = arpFile

	r2 := httptest.NewRequest(http.MethodGet, "/tbsgagtech/v1/modules/devices/dev_1", nil)
	r2.Header.Set("X-Forwarded-For", "192.168.1.77, 10.0.0.1")
	r2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Edg/120.0.0.0")
	id2 := tracker.ResolveClientIdentity(r2)
	if id2.MACAddress != "12:34:56:78:9A:BC" || id2.MACSource != "LAN_ARP" || id2.DeviceLabel != "Windows · Edge" {
		t.Fatalf("unexpected ARP identity: %+v", id2)
	}

	// 3. Internet fallback fingerprint (no MAC, zero ARP ignored)
	r3 := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/forecast/fcp_1", nil)
	r3.Header.Set("X-Real-IP", "192.168.1.50")
	r3.Header.Set("User-Agent", "curl/8.4.0")
	id3 := tracker.ResolveClientIdentity(r3)
	if id3.MACAddress != "" || id3.MACSource != "INTERNET_FINGERPRINT" || !strings.HasPrefix(id3.DeviceFingerprint, "FP-") || !strings.HasPrefix(id3.DeviceKey, "fp:FP-") {
		t.Fatalf("unexpected fingerprint fallback identity: %+v", id3)
	}

	// Record hits and check summary + StatsSince
	tracker.RecordAccess(context.Background(), r1, "API_DATA", r1.URL.Path, "Station Alpha", 1, http.StatusOK)
	tracker.RecordAccess(context.Background(), r2, "API_PAGE", r2.URL.Path, "Station Alpha", 1, http.StatusOK)
	tracker.RecordAccess(context.Background(), r3, "API_DATA", r3.URL.Path, "invalid-forecast", 1, http.StatusBadRequest)

	sum := tracker.GetSummary()
	if sum.TotalHits != 3 || sum.PageHits != 1 || sum.APIHits != 2 || sum.DeniedHits != 1 || sum.UniqueDevices != 3 || sum.MACKnownDevices != 2 {
		t.Fatalf("unexpected summary: %+v", sum)
	}

	tot, pages, apis, denied, uniq, top := tracker.StatsSince(time.Now().UTC().Add(-1 * time.Hour))
	if tot != 3 || pages != 1 || apis != 2 || denied != 1 || uniq != 3 || len(top) != 3 {
		t.Fatalf("unexpected StatsSince: tot=%d pages=%d apis=%d denied=%d uniq=%d top=%d", tot, pages, apis, denied, uniq, len(top))
	}
}

func TestPhase2_DailyReportDryRunAndVietnameseHTML(t *testing.T) {
	tracker := NewAccessTracker()
	codec := security.NewResourceTokenCodec("secret")
	log := logger.NewJSONLogger(io.Discard, "INFO")

	r := httptest.NewRequest(http.MethodGet, "/api/tbsgagtech/v1/modules/devices/dev_1", nil)
	r.RemoteAddr = "198.51.100.42:54321"
	r.Header.Set("X-Device-MAC", "DE:AD:BE:EF:00:01")
	tracker.RecordAccess(context.Background(), r, "API_DATA", r.URL.Path, "Trạm Bình Phước", 1, http.StatusOK)

	svc := NewDailyReportService(EmailReportConfig{
		RecipientEmail: "phphuc0539@gmail.com",
		ReportHourVN:   7,
	}, tracker, codec, log)

	if svc.Mode() != "DRY_RUN_PREVIEW" {
		t.Fatalf("expected DRY_RUN_PREVIEW without SMTP creds, got %s", svc.Mode())
	}

	rep := svc.GenerateAndDispatch(context.Background(), "admin@tanbaocorp.vn")
	if rep.DeliveryMode != "DRY_RUN_PREVIEW" || rep.TotalHits != 1 || rep.UniqueDevices != 1 {
		t.Fatalf("unexpected report record: %+v", rep)
	}
	if !strings.Contains(rep.BodyHTML, "Báo cáo truy cập API hằng ngày") || !strings.Contains(rep.BodyHTML, "DE:AD:BE:EF:00:01") || !strings.Contains(rep.BodyHTML, "Trạm Bình Phước") {
		t.Fatalf("expected Vietnamese HTML report content, got: %s", rep.BodyHTML)
	}
	if len(svc.ListReports()) != 1 {
		t.Fatalf("expected 1 stored report, got %d", len(svc.ListReports()))
	}
}
