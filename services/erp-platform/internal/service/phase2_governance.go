package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

type AccessDeviceRecord = domain.AccessDeviceRecord
type AccessLogRecord = domain.AccessLogRecord
type AccessSummary = domain.AccessSummary
type PaginationMeta = domain.PaginationMeta
type EmailReportRecord = domain.EmailReportRecord

const (
	defaultAccessPageSize = 10
	maxAccessPageSize     = 100
)

// AccessSummaryQuery configures independent pagination for tracked devices and access logs.
type AccessSummaryQuery struct {
	DevicesPage     int
	DevicesPageSize int
	LogsPage        int
	LogsPageSize    int
}

var macRegex = regexp.MustCompile(`^([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}$`)

// ClientIdentity represents the resolved network and device fingerprint of a caller.
type ClientIdentity struct {
	DeviceKey         string
	MACAddress        string
	MACSource         string
	DeviceFingerprint string
	ClientIP          string
	UserAgent         string
	DeviceLabel       string
}

// AccessTracker records and aggregates API & standalone module access per MAC/fingerprint.
type AccessTracker struct {
	mu           sync.RWMutex
	devices      map[string]*AccessDeviceRecord
	logs         []AccessLogRecord
	maxLogs      int
	arpFilePath  string
	upsertDevice func(AccessDeviceRecord) error
	insertLog    func(AccessLogRecord) error
}

// NewAccessTracker constructs an in-memory AccessTracker capped at 500 recent access logs.
func NewAccessTracker() *AccessTracker {
	return &AccessTracker{
		devices:     make(map[string]*AccessDeviceRecord),
		logs:        make([]AccessLogRecord, 0, 64),
		maxLogs:     500,
		arpFilePath: "/proc/net/arp",
	}
}

// SetPersistenceHooks configures non-blocking persistence callbacks for devices and access logs.
func (t *AccessTracker) SetPersistenceHooks(upsertDevice func(AccessDeviceRecord) error, insertLog func(AccessLogRecord) error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.upsertDevice = upsertDevice
	t.insertLog = insertLog
}

// LoadState hydrates persisted devices and access logs into memory.
func (t *AccessTracker) LoadState(devices []AccessDeviceRecord, logs []AccessLogRecord) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, d := range devices {
		if strings.TrimSpace(d.DeviceKey) == "" {
			continue
		}
		copyDev := d
		t.devices[d.DeviceKey] = &copyDev
	}
	if len(logs) > 0 {
		copied := make([]AccessLogRecord, len(logs))
		copy(copied, logs)
		sort.SliceStable(copied, func(i, j int) bool {
			return copied[i].AccessedAtUTC.After(copied[j].AccessedAtUTC)
		})
		if len(copied) > t.maxLogs {
			copied = copied[:t.maxLogs]
		}
		t.logs = copied
	}
}

// ResolveClientIdentity resolves client IP, optional LAN/header MAC address, deterministic fingerprint, and device label.
func (t *AccessTracker) ResolveClientIdentity(r *http.Request) ClientIdentity {
	ip := extractRequestIP(r)
	ua := ""
	var headerMAC string
	if r != nil {
		ua = strings.TrimSpace(r.UserAgent())
		if len(ua) > 300 {
			ua = ua[:300]
		}
		headerMAC = strings.TrimSpace(r.Header.Get("X-Device-MAC"))
		if headerMAC == "" {
			headerMAC = strings.TrimSpace(r.Header.Get("X-Client-MAC"))
		}
	}

	mac := ""
	macSource := "INTERNET_FINGERPRINT"
	if norm, ok := normalizeMAC(headerMAC); ok {
		mac = norm
		macSource = "HEADER_X_DEVICE_MAC"
	} else if arpMAC, ok := lookupARPMAC(t.arpFilePath, ip); ok {
		mac = arpMAC
		macSource = "LAN_ARP"
	}

	sum := sha256.Sum256([]byte(ip + "|" + ua))
	fp := "FP-" + strings.ToUpper(hex.EncodeToString(sum[:])[:12])

	deviceKey := "fp:" + fp
	if mac != "" {
		deviceKey = "mac:" + mac
	}

	return ClientIdentity{
		DeviceKey:         deviceKey,
		MACAddress:        mac,
		MACSource:         macSource,
		DeviceFingerprint: fp,
		ClientIP:          ip,
		UserAgent:         ua,
		DeviceLabel:       parseDeviceLabel(ua),
	}
}

func extractRequestIP(r *http.Request) string {
	if r == nil {
		return "127.0.0.1"
	}
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		return cf
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	if host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "127.0.0.1"
}

func normalizeMAC(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if !macRegex.MatchString(trimmed) {
		return "", false
	}
	norm := strings.ToUpper(strings.ReplaceAll(trimmed, "-", ":"))
	if norm == "00:00:00:00:00:00" {
		return "", false
	}
	return norm, true
}

func lookupARPMAC(arpPath, targetIP string) (string, bool) {
	if strings.TrimSpace(arpPath) == "" || strings.TrimSpace(targetIP) == "" {
		return "", false
	}
	raw, err := os.ReadFile(arpPath)
	if err != nil {
		return "", false
	}
	lines := strings.Split(string(raw), "\n")
	for i, line := range lines {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if fields[0] == targetIP {
			if mac, ok := normalizeMAC(fields[3]); ok {
				return mac, true
			}
		}
	}
	return "", false
}

func parseDeviceLabel(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "iphone"):
		if strings.Contains(l, "crios") {
			return "iPhone · Chrome"
		}
		return "iPhone · Safari"
	case strings.Contains(l, "ipad"):
		return "iPad · Safari"
	case strings.Contains(l, "android"):
		if strings.Contains(l, "edg") {
			return "Android · Edge"
		}
		return "Android · Chrome"
	case strings.Contains(l, "windows"):
		if strings.Contains(l, "edg/") {
			return "Windows · Edge"
		}
		if strings.Contains(l, "firefox/") {
			return "Windows · Firefox"
		}
		if strings.Contains(l, "chrome/") {
			return "Windows · Chrome"
		}
		return "Windows · Browser"
	case strings.Contains(l, "macintosh") || strings.Contains(l, "mac os x"):
		if strings.Contains(l, "edg/") {
			return "macOS · Edge"
		}
		if strings.Contains(l, "chrome/") {
			return "macOS · Chrome"
		}
		if strings.Contains(l, "firefox/") {
			return "macOS · Firefox"
		}
		return "macOS · Safari"
	case strings.Contains(l, "linux"):
		if strings.Contains(l, "chrome/") {
			return "Linux · Chrome"
		}
		if strings.Contains(l, "firefox/") {
			return "Linux · Firefox"
		}
		return "Linux · Client"
	case strings.Contains(l, "mozilla/"):
		return "Web Browser"
	default:
		return "API Client"
	}
}

func newGovernanceID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(buf)
}

// RecordAccess records an API or module page access event for the resolved client identity.
func (t *AccessTracker) RecordAccess(_ context.Context, r *http.Request, resourceType, resourcePath, resourceName string, tokenGen, statusCode int) {
	if t == nil {
		return
	}
	ident := t.ResolveClientIdentity(r)
	now := time.Now().UTC()

	t.mu.Lock()
	dev, ok := t.devices[ident.DeviceKey]
	if !ok {
		dev = &AccessDeviceRecord{
			DeviceKey:         ident.DeviceKey,
			MACAddress:        ident.MACAddress,
			MACSource:         ident.MACSource,
			DeviceFingerprint: ident.DeviceFingerprint,
			FirstSeenUTC:      now,
		}
		t.devices[ident.DeviceKey] = dev
	}
	dev.MACAddress = ident.MACAddress
	dev.MACSource = ident.MACSource
	dev.DeviceFingerprint = ident.DeviceFingerprint
	dev.ClientIP = ident.ClientIP
	dev.UserAgent = ident.UserAgent
	dev.DeviceLabel = ident.DeviceLabel
	dev.AccessCount++
	switch resourceType {
	case "API_PAGE":
		dev.PageHits++
	case "API_DATA":
		dev.APIHits++
	}
	if statusCode >= 400 {
		dev.DeniedHits++
	}
	dev.LastResource = resourceName
	dev.LastResourceType = resourceType
	dev.LastSeenUTC = now

	devCopy := *dev
	logEntry := AccessLogRecord{
		ID:                newGovernanceID("acc"),
		DeviceKey:         ident.DeviceKey,
		MACAddress:        ident.MACAddress,
		MACSource:         ident.MACSource,
		DeviceFingerprint: ident.DeviceFingerprint,
		ClientIP:          ident.ClientIP,
		DeviceLabel:       ident.DeviceLabel,
		ResourceType:      resourceType,
		ResourcePath:      resourcePath,
		ResourceName:      resourceName,
		TokenGeneration:   tokenGen,
		HTTPStatus:        statusCode,
		AccessedAtUTC:     now,
	}
	t.logs = append([]AccessLogRecord{logEntry}, t.logs...)
	if len(t.logs) > t.maxLogs {
		t.logs = t.logs[:t.maxLogs]
	}

	upsertFn := t.upsertDevice
	insertFn := t.insertLog
	t.mu.Unlock()

	if upsertFn != nil || insertFn != nil {
		go func() {
			if upsertFn != nil {
				_ = upsertFn(devCopy)
			}
			if insertFn != nil {
				_ = insertFn(logEntry)
			}
		}()
	}
}

func normalizePaginationParams(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultAccessPageSize
	}
	if pageSize > maxAccessPageSize {
		pageSize = maxAccessPageSize
	}
	return page, pageSize
}

func paginateBounds(totalCount, page, pageSize int) (int, int, PaginationMeta) {
	if totalCount < 0 {
		totalCount = 0
	}
	safePage, safeSize := normalizePaginationParams(page, pageSize)
	totalPages := 0
	if totalCount > 0 {
		totalPages = (totalCount-1)/safeSize + 1
	}
	meta := PaginationMeta{
		Page:       safePage,
		PageSize:   safeSize,
		TotalCount: totalCount,
		TotalPages: totalPages,
	}
	if totalCount == 0 || safePage > totalPages {
		return totalCount, totalCount, meta
	}
	start := (safePage - 1) * safeSize
	end := totalCount
	if totalCount-start > safeSize {
		end = start + safeSize
	}
	return start, end, meta
}

func (t *AccessTracker) snapshotDevicesLocked() (devs []AccessDeviceRecord, total, pageHits, apiHits, denied int64, macKnown int) {
	devs = make([]AccessDeviceRecord, 0, len(t.devices))
	for _, d := range t.devices {
		devs = append(devs, *d)
		total += d.AccessCount
		pageHits += d.PageHits
		apiHits += d.APIHits
		denied += d.DeniedHits
		if d.MACAddress != "" {
			macKnown++
		}
	}
	sort.Slice(devs, func(i, j int) bool {
		if devs[i].LastSeenUTC.Equal(devs[j].LastSeenUTC) {
			if devs[i].AccessCount == devs[j].AccessCount {
				return devs[i].DeviceKey < devs[j].DeviceKey
			}
			return devs[i].AccessCount > devs[j].AccessCount
		}
		return devs[i].LastSeenUTC.After(devs[j].LastSeenUTC)
	})
	return devs, total, pageHits, apiHits, denied, macKnown
}

// GetPaginatedDevices returns a single page of tracked access devices ordered by most recent access.
func (t *AccessTracker) GetPaginatedDevices(page, pageSize int) ([]AccessDeviceRecord, PaginationMeta) {
	if t == nil {
		_, _, meta := paginateBounds(0, page, pageSize)
		return []AccessDeviceRecord{}, meta
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	devs, _, _, _, _, _ := t.snapshotDevicesLocked()
	start, end, meta := paginateBounds(len(devs), page, pageSize)
	if start >= len(devs) {
		return []AccessDeviceRecord{}, meta
	}
	paged := make([]AccessDeviceRecord, end-start)
	copy(paged, devs[start:end])
	return paged, meta
}

// GetPaginatedLogs returns a single page of retained access logs (up to maxLogs) ordered newest first.
func (t *AccessTracker) GetPaginatedLogs(page, pageSize int) ([]AccessLogRecord, PaginationMeta) {
	if t == nil {
		_, _, meta := paginateBounds(0, page, pageSize)
		return []AccessLogRecord{}, meta
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	start, end, meta := paginateBounds(len(t.logs), page, pageSize)
	if start >= len(t.logs) {
		return []AccessLogRecord{}, meta
	}
	paged := make([]AccessLogRecord, end-start)
	copy(paged, t.logs[start:end])
	return paged, meta
}

// GetPaginatedSummary returns global KPIs across all devices along with independently paginated devices and access logs.
func (t *AccessTracker) GetPaginatedSummary(q AccessSummaryQuery) AccessSummary {
	if t == nil {
		_, _, devMeta := paginateBounds(0, q.DevicesPage, q.DevicesPageSize)
		_, _, logMeta := paginateBounds(0, q.LogsPage, q.LogsPageSize)
		return AccessSummary{
			Devices:           []AccessDeviceRecord{},
			RecentLogs:        []AccessLogRecord{},
			DevicesPagination: devMeta,
			LogsPagination:    logMeta,
		}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	devs, total, pageHits, apiHits, denied, macKnown := t.snapshotDevicesLocked()

	dStart, dEnd, devMeta := paginateBounds(len(devs), q.DevicesPage, q.DevicesPageSize)
	pagedDevs := []AccessDeviceRecord{}
	if dStart < len(devs) {
		pagedDevs = make([]AccessDeviceRecord, dEnd-dStart)
		copy(pagedDevs, devs[dStart:dEnd])
	}

	lStart, lEnd, logMeta := paginateBounds(len(t.logs), q.LogsPage, q.LogsPageSize)
	pagedLogs := []AccessLogRecord{}
	if lStart < len(t.logs) {
		pagedLogs = make([]AccessLogRecord, lEnd-lStart)
		copy(pagedLogs, t.logs[lStart:lEnd])
	}

	return AccessSummary{
		TotalHits:         total,
		PageHits:          pageHits,
		APIHits:           apiHits,
		DeniedHits:        denied,
		UniqueDevices:     len(devs),
		MACKnownDevices:   macKnown,
		Devices:           pagedDevs,
		RecentLogs:        pagedLogs,
		DevicesPagination: devMeta,
		LogsPagination:    logMeta,
	}
}

// GetSummary returns aggregated device telemetry and the first page (10 records) of devices and access logs.
func (t *AccessTracker) GetSummary() AccessSummary {
	return t.GetPaginatedSummary(AccessSummaryQuery{
		DevicesPage:     1,
		DevicesPageSize: defaultAccessPageSize,
		LogsPage:        1,
		LogsPageSize:    defaultAccessPageSize,
	})
}

// StatsSince computes hit totals and top active devices since the specified UTC cutoff.
func (t *AccessTracker) StatsSince(cutoff time.Time) (total, pageHits, apiHits, denied, uniqueDevs int, topDevices []AccessDeviceRecord) {
	if t == nil {
		return 0, 0, 0, 0, 0, nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	hitsByDev := make(map[string]int64)
	for _, l := range t.logs {
		if l.AccessedAtUTC.Before(cutoff) {
			continue
		}
		total++
		switch l.ResourceType {
		case "API_PAGE":
			pageHits++
		case "API_DATA":
			apiHits++
		}
		if l.HTTPStatus >= 400 {
			denied++
		}
		hitsByDev[l.DeviceKey]++
	}

	uniqueDevs = len(hitsByDev)
	topDevices = make([]AccessDeviceRecord, 0, len(hitsByDev))
	for k, windowHits := range hitsByDev {
		if dev, ok := t.devices[k]; ok {
			copyDev := *dev
			copyDev.AccessCount = windowHits
			topDevices = append(topDevices, copyDev)
		}
	}
	sort.Slice(topDevices, func(i, j int) bool {
		if topDevices[i].AccessCount == topDevices[j].AccessCount {
			return topDevices[i].LastSeenUTC.After(topDevices[j].LastSeenUTC)
		}
		return topDevices[i].AccessCount > topDevices[j].AccessCount
	})
	if len(topDevices) > 10 {
		topDevices = topDevices[:10]
	}
	return total, pageHits, apiHits, denied, uniqueDevs, topDevices
}

// ListIPAccessSummary aggregates total hits, page/data/denied breakdown, and latest access time per client IP.
func (t *AccessTracker) ListIPAccessSummary(page, pageSize int) (rows []domain.IPAccessSummaryRow, totalHits int64, uniqueIPs int, meta PaginationMeta) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 5
	}
	if pageSize > maxAccessPageSize {
		pageSize = maxAccessPageSize
	}
	if t == nil {
		return []domain.IPAccessSummaryRow{}, 0, 0, PaginationMeta{Page: page, PageSize: pageSize, TotalCount: 0, TotalPages: 1}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	byIP := make(map[string]*domain.IPAccessSummaryRow)
	for _, d := range t.devices {
		ip := strings.TrimSpace(d.ClientIP)
		if ip == "" {
			ip = "unknown"
		}
		totalHits += d.AccessCount
		row, ok := byIP[ip]
		if !ok {
			row = &domain.IPAccessSummaryRow{
				ClientIP:        ip,
				DeviceLabel:     d.DeviceLabel,
				LastResource:    d.LastResource,
				LastAccessedUTC: d.LastSeenUTC,
			}
			byIP[ip] = row
		}
		row.TotalHits += d.AccessCount
		row.PageHits += d.PageHits
		row.APIHits += d.APIHits
		row.DeniedHits += d.DeniedHits
		if d.LastSeenUTC.After(row.LastAccessedUTC) {
			row.LastAccessedUTC = d.LastSeenUTC
			if d.LastResource != "" {
				row.LastResource = d.LastResource
			}
			if d.DeviceLabel != "" {
				row.DeviceLabel = d.DeviceLabel
			}
		}
	}

	all := make([]domain.IPAccessSummaryRow, 0, len(byIP))
	for _, r := range byIP {
		all = append(all, *r)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].LastAccessedUTC.After(all[j].LastAccessedUTC)
	})
	uniqueIPs = len(all)
	totalPages := (uniqueIPs + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * pageSize
	if start > uniqueIPs {
		start = uniqueIPs
	}
	end := start + pageSize
	if end > uniqueIPs {
		end = uniqueIPs
	}
	return all[start:end], totalHits, uniqueIPs, PaginationMeta{
		Page:       page,
		PageSize:   pageSize,
		TotalCount: uniqueIPs,
		TotalPages: totalPages,
	}
}

// EmailReportConfig configures SMTP delivery and the daily Vietnam-timezone schedule.
