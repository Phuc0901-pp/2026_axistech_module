package service

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

type EmailReportConfig struct {
	RecipientEmail string
	ReportHourVN   int
	SMTPHost       string
	SMTPPort       int
	SMTPUsername   string
	SMTPPassword   string
	SMTPFrom       string
}

// DailyReportService generates Vietnamese daily API/device reports and dispatches via SMTP or dry-run preview.
type DailyReportService struct {
	mu                  sync.RWMutex
	cfg                 EmailReportConfig
	access              *AccessTracker
	tokens              *security.ResourceTokenCodec
	log                 *slog.Logger
	reports             []EmailReportRecord
	maxReports          int
	lastScheduledDateVN string
	saveHook            func(EmailReportRecord) error
}

// NewDailyReportService initializes the daily reporting engine with safe Vietnam defaults.
func NewDailyReportService(cfg EmailReportConfig, access *AccessTracker, tokens *security.ResourceTokenCodec, log *slog.Logger) *DailyReportService {
	if strings.TrimSpace(cfg.RecipientEmail) == "" {
		cfg.RecipientEmail = "phphuc0539@gmail.com"
		if cfg.ReportHourVN == 0 && strings.TrimSpace(cfg.SMTPHost) == "" {
			cfg.ReportHourVN = 7
		}
	}
	if cfg.ReportHourVN < 0 || cfg.ReportHourVN > 23 {
		cfg.ReportHourVN = 7
	}
	if cfg.SMTPPort <= 0 {
		cfg.SMTPPort = 587
	}
	if strings.TrimSpace(cfg.SMTPFrom) == "" {
		cfg.SMTPFrom = strings.TrimSpace(cfg.SMTPUsername)
	}
	return &DailyReportService{
		cfg:        cfg,
		access:     access,
		tokens:     tokens,
		log:        log,
		reports:    make([]EmailReportRecord, 0, 16),
		maxReports: 60,
	}
}

// Mode returns SMTP_ACTIVE when SMTP credentials are configured, otherwise DRY_RUN_PREVIEW.
func (s *DailyReportService) Mode() string {
	if s == nil {
		return "DRY_RUN_PREVIEW"
	}
	if strings.TrimSpace(s.cfg.SMTPHost) != "" &&
		strings.TrimSpace(s.cfg.SMTPUsername) != "" &&
		s.cfg.SMTPPassword != "" {
		return "SMTP_ACTIVE"
	}
	return "DRY_RUN_PREVIEW"
}

// RecipientEmail returns the configured destination email address.
func (s *DailyReportService) RecipientEmail() string {
	if s == nil {
		return "phphuc0539@gmail.com"
	}
	return s.cfg.RecipientEmail
}

// ReportHourVN returns the configured Vietnam local hour (0..23) for scheduled dispatch.
func (s *DailyReportService) ReportHourVN() int {
	if s == nil {
		return 7
	}
	return s.cfg.ReportHourVN
}

// SetPersistenceHook registers an optional storage callback for generated report records.
func (s *DailyReportService) SetPersistenceHook(fn func(EmailReportRecord) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveHook = fn
}

// LoadReports hydrates persisted daily reports into memory.
func (s *DailyReportService) LoadReports(reports []EmailReportRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make([]EmailReportRecord, len(reports))
	copy(copied, reports)
	sort.SliceStable(copied, func(i, j int) bool {
		return copied[i].SentAtUTC.After(copied[j].SentAtUTC)
	})
	if len(copied) > s.maxReports {
		copied = copied[:s.maxReports]
	}
	s.reports = copied
	vnLoc := time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	for _, rep := range copied {
		if strings.Contains(rep.BodyHTML, "<strong>scheduler-07h-vn</strong>") {
			if !rep.SentAtUTC.IsZero() {
				s.lastScheduledDateVN = rep.SentAtUTC.In(vnLoc).Format("2006-01-02")
			} else {
				s.lastScheduledDateVN = rep.ReportDateVN
			}
			break
		}
	}
}

// ListReports returns stored email report previews/deliveries ordered newest first.
func (s *DailyReportService) ListReports() []EmailReportRecord {
	if s == nil {
		return []EmailReportRecord{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]EmailReportRecord, len(s.reports))
	copy(out, s.reports)
	return out
}

// GenerateAndDispatch computes the last 24h access summary, renders Vietnamese HTML, and sends or previews the report.
func (s *DailyReportService) GenerateAndDispatch(_ context.Context, triggerActor string) EmailReportRecord {
	vnLoc := time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	nowUTC := time.Now().UTC()
	nowVN := nowUTC.In(vnLoc)
	reportDateVN := nowVN.Format("2006-01-02")
	cutoff := nowUTC.Add(-24 * time.Hour)

	total, pageHits, apiHits, denied, uniqueDevs, topDevices := s.access.StatsSince(cutoff)

	var pol security.TokenPolicyState
	if s.tokens != nil {
		pol = s.tokens.GetPolicy()
	}

	nextRotText := "Không tự động xoay (Thủ công)"
	if pol.AutoRotateEnabled && pol.NextRotationUTC != nil {
		nextRotText = pol.NextRotationUTC.In(vnLoc).Format("02/01/2006 15:04:05 (UTC+7)")
	}

	subject := fmt.Sprintf("[Module Axistech] Báo cáo truy cập API hằng ngày (%s · %02d:00 UTC+7)", reportDateVN, s.cfg.ReportHourVN)
	bodyHTML := renderDailyReportHTML(nowVN, triggerActor, total, pageHits, apiHits, denied, uniqueDevs, topDevices, pol.Generation, nextRotText)

	mode := s.Mode()
	deliveryMode := "DRY_RUN_PREVIEW"
	errMsg := ""
	if mode == "SMTP_ACTIVE" {
		if err := sendSMTPStartTLS(s.cfg, subject, bodyHTML); err != nil {
			deliveryMode = "SMTP_FAILED"
			errMsg = err.Error()
			if s.log != nil {
				s.log.Warn("Daily SMTP report delivery failed", "recipient", s.cfg.RecipientEmail, "error", errMsg)
			}
		} else {
			deliveryMode = "SMTP_SENT"
			if s.log != nil {
				s.log.Info("Daily SMTP report delivered", "recipient", s.cfg.RecipientEmail, "date_vn", reportDateVN)
			}
		}
	}

	rec := EmailReportRecord{
		ID:             newGovernanceID("rep"),
		RecipientEmail: s.cfg.RecipientEmail,
		ReportDateVN:   reportDateVN,
		DeliveryMode:   deliveryMode,
		TotalHits:      total,
		PageHits:       pageHits,
		APIHits:        apiHits,
		UniqueDevices:  uniqueDevs,
		Subject:        subject,
		BodyHTML:       bodyHTML,
		ErrorMessage:   errMsg,
		SentAtUTC:      nowUTC,
	}

	s.mu.Lock()
	s.reports = append([]EmailReportRecord{rec}, s.reports...)
	if len(s.reports) > s.maxReports {
		s.reports = s.reports[:s.maxReports]
	}
	saveFn := s.saveHook
	s.mu.Unlock()

	if saveFn != nil {
		go func() {
			_ = saveFn(rec)
		}()
	}
	return rec
}

// StartScheduler runs a 30-second ticker and dispatches the daily report once per day at ReportHourVN (UTC+7).
func (s *DailyReportService) StartScheduler(ctx context.Context) {
	if s == nil {
		return
	}
	vnLoc := time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			nowVN := time.Now().In(vnLoc)
			if nowVN.Hour() != s.cfg.ReportHourVN {
				continue
			}
			todayVN := nowVN.Format("2006-01-02")
			s.mu.Lock()
			alreadySent := s.lastScheduledDateVN == todayVN
			if !alreadySent {
				s.lastScheduledDateVN = todayVN
			}
			s.mu.Unlock()
			if !alreadySent {
				s.GenerateAndDispatch(ctx, "scheduler-07h-vn")
			}
		}
	}
}

func renderDailyReportHTML(
	nowVN time.Time,
	actor string,
	total, pageHits, apiHits, denied, uniqueDevs int,
	topDevices []AccessDeviceRecord,
	tokenGen int,
	nextRotText string,
) string {
	var rows strings.Builder
	if len(topDevices) == 0 {
		rows.WriteString(`<tr><td colspan="6" style="padding:10px;border:1px solid #d1d5db;text-align:center;color:#6b7280;">Chưa ghi nhận lượt truy cập thiết bị nào trong 24 giờ qua.</td></tr>`)
	} else {
		for _, d := range topDevices {
			macOrFP := d.MACAddress
			if macOrFP == "" {
				macOrFP = d.DeviceFingerprint
			}
			rows.WriteString(fmt.Sprintf(
				`<tr>
					<td style="padding:8px;border:1px solid #d1d5db;font-family:monospace;">%s</td>
					<td style="padding:8px;border:1px solid #d1d5db;">%s</td>
					<td style="padding:8px;border:1px solid #d1d5db;font-family:monospace;">%s</td>
					<td style="padding:8px;border:1px solid #d1d5db;">%s</td>
					<td style="padding:8px;border:1px solid #d1d5db;text-align:right;font-weight:600;">%d</td>
					<td style="padding:8px;border:1px solid #d1d5db;">%s</td>
				</tr>`,
				html.EscapeString(macOrFP),
				html.EscapeString(d.MACSource),
				html.EscapeString(d.ClientIP),
				html.EscapeString(d.DeviceLabel),
				d.AccessCount,
				html.EscapeString(d.LastResource),
			))
		}
	}

	cleanActor := strings.TrimSpace(actor)
	if cleanActor == "" {
		cleanActor = "system"
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="vi">
<head><meta charset="utf-8"><title>Báo cáo truy cập API Module Axistech</title></head>
<body style="font-family:Arial,Helvetica,sans-serif;color:#111827;background:#f9fafb;padding:20px;">
  <div style="max-width:780px;margin:0 auto;background:#ffffff;border:1px solid #e5e7eb;border-radius:10px;padding:24px;">
    <h2 style="margin:0 0 6px;color:#0f766e;">Module Axistech · Báo cáo truy cập API hằng ngày</h2>
    <p style="margin:0 0 18px;color:#4b5563;font-size:13px;">Thời gian tổng hợp: <strong>%s</strong> · Kích hoạt bởi: <strong>%s</strong></p>
    <table style="width:100%%;border-collapse:collapse;margin-bottom:18px;">
      <tr>
        <td style="padding:10px;border:1px solid #e5e7eb;background:#f0fdfa;">Tổng lượt (24h): <strong>%d</strong></td>
        <td style="padding:10px;border:1px solid #e5e7eb;background:#f0fdfa;">Trang Module: <strong>%d</strong></td>
        <td style="padding:10px;border:1px solid #e5e7eb;background:#f0fdfa;">API Dữ liệu: <strong>%d</strong></td>
        <td style="padding:10px;border:1px solid #e5e7eb;background:#fef2f2;">Từ chối (4xx): <strong>%d</strong></td>
        <td style="padding:10px;border:1px solid #e5e7eb;background:#eff6ff;">Thiết bị: <strong>%d</strong></td>
      </tr>
    </table>
    <p style="font-size:13px;margin:0 0 14px;">
      <strong>Token Generation hiện hành:</strong> Gen #%d &nbsp;|&nbsp;
      <strong>Lịch xoay tự động kế tiếp:</strong> %s
    </p>
    <h3 style="margin:14px 0 8px;font-size:15px;">Danh sách thiết bị truy cập nổi bật (24h qua)</h3>
    <table style="width:100%%;border-collapse:collapse;font-size:12px;">
      <thead>
        <tr style="background:#f3f4f6;text-align:left;">
          <th style="padding:8px;border:1px solid #d1d5db;">MAC / Fingerprint</th>
          <th style="padding:8px;border:1px solid #d1d5db;">Nguồn định danh</th>
          <th style="padding:8px;border:1px solid #d1d5db;">Địa chỉ IP</th>
          <th style="padding:8px;border:1px solid #d1d5db;">Thiết bị</th>
          <th style="padding:8px;border:1px solid #d1d5db;text-align:right;">Lượt (24h)</th>
          <th style="padding:8px;border:1px solid #d1d5db;">Tài nguyên gần nhất</th>
        </tr>
      </thead>
      <tbody>%s</tbody>
    </table>
  </div>
</body>
</html>`,
		html.EscapeString(nowVN.Format("02/01/2006 15:04:05 (UTC+7)")),
		html.EscapeString(cleanActor),
		total, pageHits, apiHits, denied, uniqueDevs,
		tokenGen,
		html.EscapeString(nextRotText),
		rows.String(),
	)
}

func sanitizeEmailHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}

func sendSMTPStartTLS(cfg EmailReportConfig, subject, bodyHTML string) error {
	host := strings.TrimSpace(cfg.SMTPHost)
	addr := net.JoinHostPort(host, strconv.Itoa(cfg.SMTPPort))
	fromAddr := sanitizeEmailHeader(cfg.SMTPFrom)
	if fromAddr == "" {
		fromAddr = sanitizeEmailHeader(cfg.SMTPUsername)
	}
	toAddr := sanitizeEmailHeader(cfg.RecipientEmail)

	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	hasAuth := strings.TrimSpace(cfg.SMTPUsername) != "" && cfg.SMTPPassword != ""
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	} else if hasAuth {
		return fmt.Errorf("smtp server does not support STARTTLS; refusing plaintext auth")
	}
	if hasAuth {
		auth := smtp.PlainAuth("", cfg.SMTPUsername, cfg.SMTPPassword, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(fromAddr); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(toAddr); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	encodedSubject := mime.BEncoding.Encode("utf-8", sanitizeEmailHeader(subject))
	msgID := fmt.Sprintf("<axistech-%d@%s>", time.Now().UnixNano(), host)
	msg := strings.Join([]string{
		fmt.Sprintf(`From: "AxisTech ERP" <%s>`, fromAddr),
		"To: " + toAddr,
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"Message-ID: " + msgID,
		"Subject: " + encodedSubject,
		"MIME-Version: 1.0",
		`Content-Type: text/html; charset="UTF-8"`,
		"",
		bodyHTML,
	}, "\r\n")
	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return client.Quit()
}

// SendTransactionalEmail dispatches an alert or activation email via STARTTLS SMTP (or dry-run preview if SMTP is not configured).
func (s *DailyReportService) SendTransactionalEmail(recipient, subject, bodyHTML string) (string, error) {
	if s == nil {
		return "DRY_RUN_PREVIEW", nil
	}
	to := sanitizeEmailHeader(recipient)
	if to == "" || !strings.Contains(to, "@") {
		return "", fmt.Errorf("invalid recipient email")
	}
	if s.Mode() != "SMTP_ACTIVE" {
		if s.log != nil {
			s.log.Info("Transactional email dry-run preview", "recipient", to, "subject", subject)
		}
		return "DRY_RUN_PREVIEW", nil
	}
	cfg := s.cfg
	cfg.RecipientEmail = to
	if err := sendSMTPStartTLS(cfg, subject, bodyHTML); err != nil {
		if s.log != nil {
			s.log.Warn("Transactional SMTP delivery failed", "recipient", to, "subject", subject, "error", err.Error())
		}
		return "SMTP_FAILED", err
	}
	if s.log != nil {
		s.log.Info("Transactional SMTP email sent", "recipient", to, "subject", subject)
	}
	return "SMTP_SENT", nil
}
