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

// CompositeComparePair stores a saved comparison pairing between two composite sources.
type CompositeComparePair struct {
	ID      string `json:"id"`
	SourceA string `json:"source_a"`
	MetricA string `json:"metric_a"`
	SourceB string `json:"source_b"`
	MetricB string `json:"metric_b"`
}

// SavedCompositeModule persists a user-created composite API module configuration.
type SavedCompositeModule struct {
	ID             string                 `json:"id"`
	Title          string                 `json:"title"`
	Token          string                 `json:"token"`
	DeviceTokens   []string               `json:"device_tokens"`
	ForecastTokens []string               `json:"forecast_tokens"`
	DeviceCount    int                    `json:"device_count"`
	ForecastCount  int                    `json:"forecast_count"`
	ComparePairs   []CompositeComparePair `json:"compare_pairs,omitempty"`
	APIURL         string                 `json:"api_url"`
	UIURL          string                 `json:"ui_url"`
	EmbedURL       string                 `json:"embed_url"`
	CreatedBy      string                 `json:"created_by"`
	CreatedAtUTC   time.Time              `json:"created_at_utc"`
	UpdatedAtUTC   time.Time              `json:"updated_at_utc"`
}

// ModuleAlertThreshold configures email notifications for a metric on an API Module.
type ModuleAlertThreshold struct {
	ID               string     `json:"id"`
	ModuleToken      string     `json:"module_token"`
	ModuleKind       string     `json:"module_kind"` // devices | forecast | composite
	ModuleLabel      string     `json:"module_label"`
	Metric           string     `json:"metric"`
	MinValue         *float64   `json:"min_value,omitempty"`
	MaxValue         *float64   `json:"max_value,omitempty"`
	Condition        string     `json:"condition"` // in_range | out_of_range
	NotifyEmail      string     `json:"notify_email"`
	CooldownMin      int        `json:"cooldown_min"`
	Enabled          bool       `json:"enabled"`
	LastTriggeredUTC *time.Time `json:"last_triggered_utc,omitempty"`
	TriggerCount     int        `json:"trigger_count"`
	CreatedAtUTC     time.Time  `json:"created_at_utc"`
	UpdatedAtUTC     time.Time  `json:"updated_at_utc"`
}

// ModuleUserAccount represents a per-API-Page registered user with 24h email activation.
type ModuleUserAccount struct {
	ID                     string     `json:"id"`
	ModuleToken            string     `json:"module_token"`
	ModuleKind             string     `json:"module_kind"`
	ModuleLabel            string     `json:"module_label"`
	Email                  string     `json:"email"`
	FullName               string     `json:"full_name"`
	PasswordHash           string     `json:"-"`
	MustChangePassword     bool       `json:"must_change_password"`
	Status                 string     `json:"status"` // PENDING_ACTIVATION | ACTIVE | LOCKED | EXPIRED
	ActivationTokenHash    string     `json:"-"`
	ActivationExpiresAtUTC time.Time  `json:"activation_expires_at_utc"`
	ActivatedAtUTC         *time.Time `json:"activated_at_utc,omitempty"`
	LastLoginAtUTC         *time.Time `json:"last_login_at_utc,omitempty"`
	LastActivityAtUTC      *time.Time `json:"last_activity_at_utc,omitempty"`
	CreatedAtUTC           time.Time  `json:"created_at_utc"`
}

// IPAccessSummaryRow aggregates access telemetry per client IP address.
type IPAccessSummaryRow struct {
	ClientIP        string    `json:"client_ip"`
	DeviceLabel     string    `json:"device_label"`
	LastResource    string    `json:"last_resource"`
	TotalHits       int64     `json:"total_hits"`
	PageHits        int64     `json:"page_hits"`
	APIHits         int64     `json:"api_hits"`
	DeniedHits      int64     `json:"denied_hits"`
	LastAccessedUTC time.Time `json:"last_accessed_utc"`
}

// CompositeCompareRecord persists a time-aligned Device vs Forecast comparison point in the database.
type CompositeCompareRecord struct {
	ID              string    `json:"id"`
	ModuleToken     string    `json:"module_token"`
	SourceA         string    `json:"source_a"`
	SourceAName     string    `json:"source_a_name"`
	MetricA         string    `json:"metric_a"`
	SourceB         string    `json:"source_b"`
	SourceBName     string    `json:"source_b_name"`
	MetricB         string    `json:"metric_b"`
	DeviceTimeUTC   string    `json:"device_time_utc"`
	ForecastTimeUTC string    `json:"forecast_time_utc"`
	ValueA          *float64  `json:"value_a,omitempty"`
	UnitA           string    `json:"unit_a"`
	ValueB          *float64  `json:"value_b,omitempty"`
	UnitB           string    `json:"unit_b"`
	AbsDiff         float64   `json:"abs_diff"`
	PctDiff         float64   `json:"pct_diff"`
	Missing         bool      `json:"missing"`
	RecordedAtUTC   time.Time `json:"recorded_at_utc"`
}
