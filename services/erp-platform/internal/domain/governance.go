package domain

import "time"

// AccessDeviceRecord aggregates per-device access metrics across MAC and Internet fingerprints.
type AccessDeviceRecord struct {
	DeviceKey         string    `json:"device_key"`
	MACAddress        string    `json:"mac_address"`
	MACSource         string    `json:"mac_source"`
	DeviceFingerprint string    `json:"device_fingerprint"`
	ClientIP          string    `json:"client_ip"`
	UserAgent         string    `json:"user_agent"`
	DeviceLabel       string    `json:"device_label"`
	AccessCount       int64     `json:"access_count"`
	PageHits          int64     `json:"page_hits"`
	APIHits           int64     `json:"api_hits"`
	DeniedHits        int64     `json:"denied_hits"`
	LastResource      string    `json:"last_resource"`
	LastResourceType  string    `json:"last_resource_type"`
	FirstSeenUTC      time.Time `json:"first_seen_utc"`
	LastSeenUTC       time.Time `json:"last_seen_utc"`
}

// AccessLogRecord captures an individual API or standalone module page hit.
type AccessLogRecord struct {
	ID                string    `json:"id"`
	DeviceKey         string    `json:"device_key"`
	MACAddress        string    `json:"mac_address"`
	MACSource         string    `json:"mac_source"`
	DeviceFingerprint string    `json:"device_fingerprint"`
	ClientIP          string    `json:"client_ip"`
	DeviceLabel       string    `json:"device_label"`
	ResourceType      string    `json:"resource_type"`
	ResourcePath      string    `json:"resource_path"`
	ResourceName      string    `json:"resource_name"`
	TokenGeneration   int       `json:"token_generation"`
	HTTPStatus        int       `json:"http_status"`
	AccessedAtUTC     time.Time `json:"accessed_at_utc"`
}

// PaginationMeta describes 1-based page metadata for paginated governance responses.
type PaginationMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalCount int `json:"total_count"`
	TotalPages int `json:"total_pages"`
}

// AccessSummary summarizes tracked devices and recent module access activity.
type AccessSummary struct {
	TotalHits         int64                `json:"total_hits"`
	PageHits          int64                `json:"page_hits"`
	APIHits           int64                `json:"api_hits"`
	DeniedHits        int64                `json:"denied_hits"`
	UniqueDevices     int                  `json:"unique_devices"`
	MACKnownDevices   int                  `json:"mac_known_devices"`
	Devices           []AccessDeviceRecord `json:"devices"`
	RecentLogs        []AccessLogRecord    `json:"recent_logs"`
	DevicesPagination PaginationMeta       `json:"devices_pagination"`
	LogsPagination    PaginationMeta       `json:"logs_pagination"`
}

// EmailReportRecord stores metadata and rendered HTML of a daily Vietnamese access report.
type EmailReportRecord struct {
	ID             string    `json:"id"`
	RecipientEmail string    `json:"recipient_email"`
	ReportDateVN   string    `json:"report_date_vn"`
	DeliveryMode   string    `json:"delivery_mode"`
	TotalHits      int       `json:"total_hits"`
	PageHits       int       `json:"page_hits"`
	APIHits        int       `json:"api_hits"`
	UniqueDevices  int       `json:"unique_devices"`
	Subject        string    `json:"subject"`
	BodyHTML       string    `json:"body_html"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	SentAtUTC      time.Time `json:"sent_at_utc"`
}
