package service

import (
	"context"
	"fmt"
	"io"
	"math"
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

type seededAccessExpected struct {
	tracker         *AccessTracker
	totalHits       int64
	pageHits        int64
	apiHits         int64
	deniedHits      int64
	uniqueDevices   int
	macKnownDevices int
	deviceKeysDesc  []string
	logIDsDesc      []string
}

func seedAccessTrackerForPagination(t *testing.T, deviceCount, logCount int) seededAccessExpected {
	t.Helper()
	tracker := NewAccessTracker()
	base := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)

	devices := make([]AccessDeviceRecord, 0, deviceCount)
	exp := seededAccessExpected{
		tracker:       tracker,
		uniqueDevices: deviceCount,
	}
	for i := 0; i < deviceCount; i++ {
		pageHits := int64(1 + (i % 3))
		apiHits := int64(2 + (i % 4))
		denied := int64(0)
		if i%5 == 0 {
			denied = 1
		}
		total := pageHits + apiHits
		mac := ""
		macSrc := "INTERNET_FINGERPRINT"
		key := fmt.Sprintf("fp:FP-%012d", i)
		if i%2 == 0 {
			mac = fmt.Sprintf("AA:BB:CC:DD:%02X:%02X", i/256, i%256)
			macSrc = "HEADER_X_DEVICE_MAC"
			key = "mac:" + mac
			exp.macKnownDevices++
		}
		dev := AccessDeviceRecord{
			DeviceKey:         key,
			MACAddress:        mac,
			MACSource:         macSrc,
			DeviceFingerprint: fmt.Sprintf("FP-%012d", i),
			ClientIP:          fmt.Sprintf("203.0.113.%d", (i%200)+1),
			UserAgent:         "Mozilla/5.0",
			DeviceLabel:       "Windows · Chrome",
			AccessCount:       total,
			PageHits:          pageHits,
			APIHits:           apiHits,
			DeniedHits:        denied,
			LastResource:      fmt.Sprintf("Device-%02d", i),
			LastResourceType:  "API_DATA",
			FirstSeenUTC:      base.Add(-time.Hour),
			LastSeenUTC:       base.Add(time.Duration(i) * time.Minute),
		}
		devices = append(devices, dev)
		exp.totalHits += total
		exp.pageHits += pageHits
		exp.apiHits += apiHits
		exp.deniedHits += denied
	}
	for i := deviceCount - 1; i >= 0; i-- {
		exp.deviceKeysDesc = append(exp.deviceKeysDesc, devices[i].DeviceKey)
	}

	logs := make([]AccessLogRecord, 0, logCount)
	for i := 0; i < logCount; i++ {
		devIdx := 0
		if deviceCount > 0 {
			devIdx = i % deviceCount
		}
		resType := "API_DATA"
		if i%3 == 0 {
			resType = "API_PAGE"
		}
		status := http.StatusOK
		if i%10 == 0 {
			status = http.StatusBadRequest
		}
		logs = append(logs, AccessLogRecord{
			ID:                fmt.Sprintf("acc-%03d", i),
			DeviceKey:         fmt.Sprintf("fp:FP-%012d", devIdx),
			DeviceFingerprint: fmt.Sprintf("FP-%012d", devIdx),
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
	for i := logCount - 1; i >= 0; i-- {
		exp.logIDsDesc = append(exp.logIDsDesc, logs[i].ID)
	}

	tracker.LoadState(devices, logs)
	return exp
}

func TestPhase2_AccessPaginationDefaultsAndMultiPageBoundaries(t *testing.T) {
	seeded := seedAccessTrackerForPagination(t, 23, 75)
	tracker := seeded.tracker

	// Default GetSummary() and GetPaginatedSummary(AccessSummaryQuery{}) return 10 items per page
	defSum := tracker.GetSummary()
	zeroQuerySum := tracker.GetPaginatedSummary(AccessSummaryQuery{})
	for label, sum := range map[string]AccessSummary{"GetSummary": defSum, "GetPaginatedSummary{}": zeroQuerySum} {
		if len(sum.Devices) != 10 {
			t.Fatalf("%s: expected 10 devices on default page 1, got %d", label, len(sum.Devices))
		}
		if len(sum.RecentLogs) != 10 {
			t.Fatalf("%s: expected 10 logs on default page 1, got %d", label, len(sum.RecentLogs))
		}
		if sum.DevicesPagination != (PaginationMeta{Page: 1, PageSize: 10, TotalCount: 23, TotalPages: 3}) {
			t.Fatalf("%s: unexpected devices_pagination: %+v", label, sum.DevicesPagination)
		}
		if sum.LogsPagination != (PaginationMeta{Page: 1, PageSize: 10, TotalCount: 75, TotalPages: 8}) {
			t.Fatalf("%s: unexpected logs_pagination: %+v", label, sum.LogsPagination)
		}
		if sum.Devices[0].DeviceKey != seeded.deviceKeysDesc[0] || sum.Devices[9].DeviceKey != seeded.deviceKeysDesc[9] {
			t.Fatalf("%s: unexpected first/last device on page 1: %s .. %s", label, sum.Devices[0].DeviceKey, sum.Devices[9].DeviceKey)
		}
		if sum.RecentLogs[0].ID != seeded.logIDsDesc[0] || sum.RecentLogs[9].ID != seeded.logIDsDesc[9] {
			t.Fatalf("%s: unexpected first/last log on page 1: %s .. %s", label, sum.RecentLogs[0].ID, sum.RecentLogs[9].ID)
		}
	}

	// Middle page (page 2 -> 10 devices, 10 logs)
	mid := tracker.GetPaginatedSummary(AccessSummaryQuery{DevicesPage: 2, DevicesPageSize: 10, LogsPage: 2, LogsPageSize: 10})
	if len(mid.Devices) != 10 || mid.Devices[0].DeviceKey != seeded.deviceKeysDesc[10] || mid.Devices[9].DeviceKey != seeded.deviceKeysDesc[19] {
		t.Fatalf("unexpected devices page 2: len=%d", len(mid.Devices))
	}
	if len(mid.RecentLogs) != 10 || mid.RecentLogs[0].ID != seeded.logIDsDesc[10] || mid.RecentLogs[9].ID != seeded.logIDsDesc[19] {
		t.Fatalf("unexpected logs page 2: len=%d", len(mid.RecentLogs))
	}

	// Verify > 60 logs are reachable (page 7 -> 10 items [60..69], page 8 -> partial last page 5 items [70..74])
	p7Logs, p7Meta := tracker.GetPaginatedLogs(7, 10)
	if len(p7Logs) != 10 || p7Meta.Page != 7 || p7Meta.TotalCount != 75 || p7Meta.TotalPages != 8 {
		t.Fatalf("unexpected logs page 7: len=%d meta=%+v", len(p7Logs), p7Meta)
	}
	if p7Logs[0].ID != seeded.logIDsDesc[60] || p7Logs[9].ID != seeded.logIDsDesc[69] {
		t.Fatalf("unexpected logs on page 7 (>60 reachable check): %s .. %s", p7Logs[0].ID, p7Logs[9].ID)
	}

	// Partial last page (devices page 3 -> 3 items; logs page 8 -> 5 items)
	last := tracker.GetPaginatedSummary(AccessSummaryQuery{DevicesPage: 3, DevicesPageSize: 10, LogsPage: 8, LogsPageSize: 10})
	if len(last.Devices) != 3 || last.Devices[0].DeviceKey != seeded.deviceKeysDesc[20] || last.Devices[2].DeviceKey != seeded.deviceKeysDesc[22] {
		t.Fatalf("expected 3 devices on partial last page 3, got %d (%+v)", len(last.Devices), last.Devices)
	}
	if len(last.RecentLogs) != 5 || last.RecentLogs[0].ID != seeded.logIDsDesc[70] || last.RecentLogs[4].ID != seeded.logIDsDesc[74] {
		t.Fatalf("expected 5 logs on partial last page 8, got %d (%+v)", len(last.RecentLogs), last.RecentLogs)
	}

	// Out-of-range page (page 99 -> non-nil empty slices with accurate totals)
	oor := tracker.GetPaginatedSummary(AccessSummaryQuery{DevicesPage: 99, DevicesPageSize: 10, LogsPage: 99, LogsPageSize: 10})
	if oor.Devices == nil || len(oor.Devices) != 0 {
		t.Fatalf("expected non-nil empty devices slice on out-of-range page, got %#v", oor.Devices)
	}
	if oor.RecentLogs == nil || len(oor.RecentLogs) != 0 {
		t.Fatalf("expected non-nil empty logs slice on out-of-range page, got %#v", oor.RecentLogs)
	}
	if oor.DevicesPagination != (PaginationMeta{Page: 99, PageSize: 10, TotalCount: 23, TotalPages: 3}) {
		t.Fatalf("unexpected out-of-range devices_pagination: %+v", oor.DevicesPagination)
	}
	if oor.LogsPagination != (PaginationMeta{Page: 99, PageSize: 10, TotalCount: 75, TotalPages: 8}) {
		t.Fatalf("unexpected out-of-range logs_pagination: %+v", oor.LogsPagination)
	}
}

func TestPhase2_AccessPaginationEmptyAndNilTracker(t *testing.T) {
	empty := NewAccessTracker()
	sum := empty.GetSummary()
	if sum.Devices == nil || len(sum.Devices) != 0 {
		t.Fatalf("expected non-nil empty devices slice, got %#v", sum.Devices)
	}
	if sum.RecentLogs == nil || len(sum.RecentLogs) != 0 {
		t.Fatalf("expected non-nil empty logs slice, got %#v", sum.RecentLogs)
	}
	if sum.DevicesPagination != (PaginationMeta{Page: 1, PageSize: 10, TotalCount: 0, TotalPages: 0}) {
		t.Fatalf("unexpected empty devices_pagination: %+v", sum.DevicesPagination)
	}
	if sum.LogsPagination != (PaginationMeta{Page: 1, PageSize: 10, TotalCount: 0, TotalPages: 0}) {
		t.Fatalf("unexpected empty logs_pagination: %+v", sum.LogsPagination)
	}
	if sum.TotalHits != 0 || sum.PageHits != 0 || sum.APIHits != 0 || sum.DeniedHits != 0 || sum.UniqueDevices != 0 || sum.MACKnownDevices != 0 {
		t.Fatalf("expected zero KPIs on empty tracker, got %+v", sum)
	}

	devs, devMeta := empty.GetPaginatedDevices(1, 10)
	if devs == nil || len(devs) != 0 || devMeta.TotalCount != 0 || devMeta.TotalPages != 0 {
		t.Fatalf("unexpected empty GetPaginatedDevices: devs=%#v meta=%+v", devs, devMeta)
	}
	logs, logMeta := empty.GetPaginatedLogs(1, 10)
	if logs == nil || len(logs) != 0 || logMeta.TotalCount != 0 || logMeta.TotalPages != 0 {
		t.Fatalf("unexpected empty GetPaginatedLogs: logs=%#v meta=%+v", logs, logMeta)
	}

	var nilTracker *AccessTracker
	nilSum := nilTracker.GetSummary()
	if nilSum.Devices == nil || nilSum.RecentLogs == nil || nilSum.DevicesPagination.TotalPages != 0 || nilSum.LogsPagination.TotalPages != 0 {
		t.Fatalf("unexpected nil tracker summary: %+v", nilSum)
	}
	nilDevs, _ := nilTracker.GetPaginatedDevices(1, 10)
	nilLogs, _ := nilTracker.GetPaginatedLogs(1, 10)
	if nilDevs == nil || nilLogs == nil {
		t.Fatalf("expected non-nil slices from nil AccessTracker")
	}
}

func TestPhase2_AccessPaginationIndependencePartitionOrderAndKPIInvariance(t *testing.T) {
	seeded := seedAccessTrackerForPagination(t, 23, 75)
	tracker := seeded.tracker

	// Independent device vs log pagination (devices_page=2, logs_page=4)
	indep := tracker.GetPaginatedSummary(AccessSummaryQuery{
		DevicesPage:     2,
		DevicesPageSize: 10,
		LogsPage:        4,
		LogsPageSize:    10,
	})
	if indep.DevicesPagination.Page != 2 || indep.LogsPagination.Page != 4 {
		t.Fatalf("expected independent pages 2 & 4, got %+v / %+v", indep.DevicesPagination, indep.LogsPagination)
	}
	if indep.Devices[0].DeviceKey != seeded.deviceKeysDesc[10] || indep.RecentLogs[0].ID != seeded.logIDsDesc[30] {
		t.Fatalf("cross-contamination between device and log pagination: dev0=%s log0=%s", indep.Devices[0].DeviceKey, indep.RecentLogs[0].ID)
	}

	// Global KPI invariance across all pages (including out-of-range)
	for _, q := range []AccessSummaryQuery{
		{DevicesPage: 1, DevicesPageSize: 10, LogsPage: 1, LogsPageSize: 10},
		{DevicesPage: 2, DevicesPageSize: 10, LogsPage: 4, LogsPageSize: 10},
		{DevicesPage: 3, DevicesPageSize: 10, LogsPage: 8, LogsPageSize: 10},
		{DevicesPage: 99, DevicesPageSize: 10, LogsPage: 99, LogsPageSize: 10},
	} {
		sum := tracker.GetPaginatedSummary(q)
		if sum.TotalHits != seeded.totalHits ||
			sum.PageHits != seeded.pageHits ||
			sum.APIHits != seeded.apiHits ||
			sum.DeniedHits != seeded.deniedHits ||
			sum.UniqueDevices != seeded.uniqueDevices ||
			sum.MACKnownDevices != seeded.macKnownDevices {
			t.Fatalf("KPI mismatch for query %+v: got %+v, want total=%d page=%d api=%d denied=%d uniq=%d mac=%d",
				q, sum, seeded.totalHits, seeded.pageHits, seeded.apiHits, seeded.deniedHits, seeded.uniqueDevices, seeded.macKnownDevices)
		}
	}

	// Complete partition check for devices across pages 1..3 (zero duplicates, preserved order)
	seenDevs := make(map[string]bool, 23)
	collectedDevs := make([]string, 0, 23)
	for p := 1; p <= 3; p++ {
		pageDevs, meta := tracker.GetPaginatedDevices(p, 10)
		if meta.Page != p || meta.TotalCount != 23 || meta.TotalPages != 3 {
			t.Fatalf("unexpected device meta on page %d: %+v", p, meta)
		}
		for i, d := range pageDevs {
			if seenDevs[d.DeviceKey] {
				t.Fatalf("duplicate device %s across pages", d.DeviceKey)
			}
			seenDevs[d.DeviceKey] = true
			collectedDevs = append(collectedDevs, d.DeviceKey)
			if i > 0 && d.LastSeenUTC.After(pageDevs[i-1].LastSeenUTC) {
				t.Fatalf("device descending order violated on page %d", p)
			}
		}
	}
	if len(collectedDevs) != 23 {
		t.Fatalf("expected 23 devices across partition, got %d", len(collectedDevs))
	}
	for i := range seeded.deviceKeysDesc {
		if collectedDevs[i] != seeded.deviceKeysDesc[i] {
			t.Fatalf("device partition mismatch at idx %d: got %s want %s", i, collectedDevs[i], seeded.deviceKeysDesc[i])
		}
	}

	// Complete partition check for logs across pages 1..8 (zero duplicates, preserved order)
	seenLogs := make(map[string]bool, 75)
	collectedLogs := make([]string, 0, 75)
	for p := 1; p <= 8; p++ {
		pageLogs, meta := tracker.GetPaginatedLogs(p, 10)
		if meta.Page != p || meta.TotalCount != 75 || meta.TotalPages != 8 {
			t.Fatalf("unexpected log meta on page %d: %+v", p, meta)
		}
		for i, l := range pageLogs {
			if seenLogs[l.ID] {
				t.Fatalf("duplicate log %s across pages", l.ID)
			}
			seenLogs[l.ID] = true
			collectedLogs = append(collectedLogs, l.ID)
			if i > 0 && l.AccessedAtUTC.After(pageLogs[i-1].AccessedAtUTC) {
				t.Fatalf("log descending order violated on page %d", p)
			}
		}
	}
	if len(collectedLogs) != 75 {
		t.Fatalf("expected 75 logs across partition, got %d", len(collectedLogs))
	}
	for i := range seeded.logIDsDesc {
		if collectedLogs[i] != seeded.logIDsDesc[i] {
			t.Fatalf("log partition mismatch at idx %d: got %s want %s", i, collectedLogs[i], seeded.logIDsDesc[i])
		}
	}
}

func TestPhase2_AccessPaginationNormalizationClampingAndLiveRecordAccess(t *testing.T) {
	seeded := seedAccessTrackerForPagination(t, 23, 75)
	tracker := seeded.tracker

	// page <= 0 -> 1; page_size <= 0 -> 10; page_size > 100 -> 100
	sumNeg := tracker.GetPaginatedSummary(AccessSummaryQuery{
		DevicesPage:     -4,
		DevicesPageSize: 0,
		LogsPage:        0,
		LogsPageSize:    500,
	})
	if sumNeg.DevicesPagination != (PaginationMeta{Page: 1, PageSize: 10, TotalCount: 23, TotalPages: 3}) {
		t.Fatalf("expected normalized devices_pagination (1,10), got %+v", sumNeg.DevicesPagination)
	}
	if len(sumNeg.Devices) != 10 {
		t.Fatalf("expected 10 devices with normalized page_size, got %d", len(sumNeg.Devices))
	}
	if sumNeg.LogsPagination != (PaginationMeta{Page: 1, PageSize: 100, TotalCount: 75, TotalPages: 1}) {
		t.Fatalf("expected clamped logs_pagination (1,100), got %+v", sumNeg.LogsPagination)
	}
	if len(sumNeg.RecentLogs) != 75 {
		t.Fatalf("expected all 75 logs when clamped page_size=100, got %d", len(sumNeg.RecentLogs))
	}

	devsClamped, devMeta := tracker.GetPaginatedDevices(0, 999)
	if devMeta.Page != 1 || devMeta.PageSize != 100 || len(devsClamped) != 23 {
		t.Fatalf("unexpected GetPaginatedDevices clamping: len=%d meta=%+v", len(devsClamped), devMeta)
	}
	logsNeg, logMeta := tracker.GetPaginatedLogs(-2, -5)
	if logMeta.Page != 1 || logMeta.PageSize != 10 || len(logsNeg) != 10 {
		t.Fatalf("unexpected GetPaginatedLogs normalization: len=%d meta=%+v", len(logsNeg), logMeta)
	}

	// Tie-breaker determinism when LastSeenUTC matches
	tieTracker := NewAccessTracker()
	sameTs := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	tieTracker.LoadState([]AccessDeviceRecord{
		{DeviceKey: "fp:B", AccessCount: 5, LastSeenUTC: sameTs},
		{DeviceKey: "fp:A", AccessCount: 5, LastSeenUTC: sameTs},
		{DeviceKey: "fp:C", AccessCount: 9, LastSeenUTC: sameTs},
	}, nil)
	tieDevs, _ := tieTracker.GetPaginatedDevices(1, 10)
	if len(tieDevs) != 3 || tieDevs[0].DeviceKey != "fp:C" || tieDevs[1].DeviceKey != "fp:A" || tieDevs[2].DeviceKey != "fp:B" {
		t.Fatalf("unexpected tie-breaker sort order: %+v", tieDevs)
	}

	// Live RecordAccess path (>10 devices & >10 logs)
	live := NewAccessTracker()
	for i := 0; i < 15; i++ {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/tbsgagtech/v1/modules/devices/dev_%d", i), nil)
		req.Header.Set("CF-Connecting-IP", fmt.Sprintf("198.51.100.%d", i+1))
		req.Header.Set("X-Device-MAC", fmt.Sprintf("DE:AD:BE:EF:00:%02X", i))
		live.RecordAccess(context.Background(), req, "API_DATA", req.URL.Path, fmt.Sprintf("Dev-%02d", i), 1, http.StatusOK)
	}
	p1 := live.GetSummary()
	if len(p1.Devices) != 10 || len(p1.RecentLogs) != 10 || p1.UniqueDevices != 15 || p1.TotalHits != 15 || p1.DevicesPagination.TotalPages != 2 || p1.LogsPagination.TotalPages != 2 {
		t.Fatalf("unexpected live RecordAccess page 1 summary: %+v", p1)
	}
	p2 := live.GetPaginatedSummary(AccessSummaryQuery{DevicesPage: 2, DevicesPageSize: 10, LogsPage: 2, LogsPageSize: 10})
	if len(p2.Devices) != 5 || len(p2.RecentLogs) != 5 {
		t.Fatalf("expected 5 devices and 5 logs on live page 2, got devs=%d logs=%d", len(p2.Devices), len(p2.RecentLogs))
	}
}

func TestPhase2_PaginateBoundsMaxIntOverflowGuard(t *testing.T) {
	tracker := NewAccessTracker()
	for i := 0; i < 15; i++ {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/tbsgagtech/v1/modules/devices/dev_%d", i), nil)
		req.Header.Set("CF-Connecting-IP", fmt.Sprintf("203.0.113.%d", i+1))
		tracker.RecordAccess(context.Background(), req, "API_DATA", req.URL.Path, fmt.Sprintf("Dev-%02d", i), 1, http.StatusOK)
	}

	sum := tracker.GetPaginatedSummary(AccessSummaryQuery{
		DevicesPage:     math.MaxInt,
		DevicesPageSize: 10,
		LogsPage:        math.MaxInt,
		LogsPageSize:    10,
	})
	if sum.Devices == nil || len(sum.Devices) != 0 {
		t.Fatalf("expected non-nil empty devices slice on math.MaxInt page, got %+v", sum.Devices)
	}
	if sum.RecentLogs == nil || len(sum.RecentLogs) != 0 {
		t.Fatalf("expected non-nil empty logs slice on math.MaxInt page, got %+v", sum.RecentLogs)
	}
	if sum.DevicesPagination.TotalCount != 15 || sum.DevicesPagination.TotalPages != 2 {
		t.Fatalf("unexpected devices pagination meta on overflow page: %+v", sum.DevicesPagination)
	}
	if sum.LogsPagination.TotalCount != 15 || sum.LogsPagination.TotalPages != 2 {
		t.Fatalf("unexpected logs pagination meta on overflow page: %+v", sum.LogsPagination)
	}

	devs, devMeta := tracker.GetPaginatedDevices(math.MaxInt, 100)
	if devs == nil || len(devs) != 0 || devMeta.TotalPages != 1 {
		t.Fatalf("unexpected GetPaginatedDevices overflow result: len=%d nil=%v meta=%+v", len(devs), devs == nil, devMeta)
	}
	logs, logMeta := tracker.GetPaginatedLogs(math.MaxInt, 100)
	if logs == nil || len(logs) != 0 || logMeta.TotalPages != 1 {
		t.Fatalf("unexpected GetPaginatedLogs overflow result: len=%d nil=%v meta=%+v", len(logs), logs == nil, logMeta)
	}
}
