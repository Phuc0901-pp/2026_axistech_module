package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config holds ISO 27001 compliant runtime configuration for the Go ERP platform.
type Config struct {
	Port                 int
	BridgeBaseURL        string
	BridgeAPIKey         string
	ERPAPIKey            string
	EncryptionKey        string
	RequireAPIKey        bool
	RateLimitRPM         int
	SyncIntervalSec      int
	DataFilePath         string
	DatabaseURL          string
	LogLevel             string
	SMTPHost             string
	SMTPPort             int
	SMTPUsername         string
	SMTPPassword         string
	SMTPFrom             string
	ReportRecipientEmail string
	ReportHourVN         int
	TokenDefaultTTLDays  int
}

// LoadFromEnv loads configuration from environment variables with safe defaults.
func LoadFromEnv() (Config, error) {
	cfg := Config{
		Port:                 8080,
		BridgeBaseURL:        "http://127.0.0.1:8001",
		BridgeAPIKey:         "dev-bridge-api-key-change-me",
		ERPAPIKey:            "dev-erp-api-key-change-me",
		EncryptionKey:        "",
		RequireAPIKey:        false,
		RateLimitRPM:         300,
		SyncIntervalSec:      10,
		DataFilePath:         "",
		LogLevel:             "INFO",
		SMTPPort:             587,
		ReportRecipientEmail: "phphuc0539@gmail.com",
		ReportHourVN:         7,
		TokenDefaultTTLDays:  7,
	}

	if v := strings.TrimSpace(os.Getenv("ERP_PORT")); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid ERP_PORT %q: %w", v, err)
		}
		cfg.Port = p
	}
	if v := strings.TrimSpace(os.Getenv("BRIDGE_BASE_URL")); v != "" {
		cfg.BridgeBaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("BRIDGE_API_KEY")); v != "" {
		cfg.BridgeAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("ERP_API_KEY")); v != "" {
		cfg.ERPAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("ERP_ENCRYPTION_KEY")); v != "" {
		cfg.EncryptionKey = v
	}
	if v := strings.TrimSpace(os.Getenv("ERP_REQUIRE_API_KEY")); v != "" {
		cfg.RequireAPIKey = strings.EqualFold(v, "true") || v == "1"
	}
	if v := strings.TrimSpace(os.Getenv("ERP_RATE_LIMIT_RPM")); v != "" {
		r, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid ERP_RATE_LIMIT_RPM %q: %w", v, err)
		}
		cfg.RateLimitRPM = r
	}
	if v := strings.TrimSpace(os.Getenv("SYNC_INTERVAL_SEC")); v != "" {
		s, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SYNC_INTERVAL_SEC %q: %w", v, err)
		}
		cfg.SyncIntervalSec = s
	}
	if v := strings.TrimSpace(os.Getenv("ERP_DATA_FILE_PATH")); v != "" {
		cfg.DataFilePath = v
	} else if v := strings.TrimSpace(os.Getenv("DATA_FILE_PATH")); v != "" {
		cfg.DataFilePath = v
	}
	if v := strings.TrimSpace(os.Getenv("ERP_DATABASE_URL")); v != "" {
		cfg.DatabaseURL = v
	} else if v := strings.TrimSpace(os.Getenv("DATABASE_URL")); v != "" {
		cfg.DatabaseURL = v
	} else if pgHost := strings.TrimSpace(os.Getenv("POSTGRES_HOST")); pgHost != "" {
		if pgPass := os.Getenv("POSTGRES_PASSWORD"); pgPass != "" {
			pgPort := strings.TrimSpace(os.Getenv("POSTGRES_PORT"))
			if pgPort == "" {
				pgPort = "5432"
			}
			pgUser := strings.TrimSpace(os.Getenv("POSTGRES_USER"))
			if pgUser == "" {
				pgUser = "agtech_admin"
			}
			pgDB := strings.TrimSpace(os.Getenv("POSTGRES_DB"))
			if pgDB == "" {
				pgDB = "TbsgAgtech_db"
			}
			u := &url.URL{
				Scheme: "postgresql",
				User:   url.UserPassword(pgUser, pgPass),
				Host:   pgHost + ":" + pgPort,
				Path:   "/" + pgDB,
			}
			cfg.DatabaseURL = u.String()
		}
	}
	if v := strings.TrimSpace(os.Getenv("LOG_LEVEL")); v != "" {
		cfg.LogLevel = strings.ToUpper(v)
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_HOST")); v != "" {
		cfg.SMTPHost = v
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_PORT")); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SMTP_PORT %q: %w", v, err)
		}
		cfg.SMTPPort = p
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_USERNAME")); v != "" {
		cfg.SMTPUsername = v
	}
	if v := os.Getenv("SMTP_PASSWORD"); v != "" {
		cfg.SMTPPassword = v
	}
	if v := strings.TrimSpace(os.Getenv("SMTP_FROM")); v != "" {
		cfg.SMTPFrom = v
	}
	if v := strings.TrimSpace(os.Getenv("REPORT_RECIPIENT_EMAIL")); v != "" {
		cfg.ReportRecipientEmail = v
	}
	if v := strings.TrimSpace(os.Getenv("REPORT_HOUR_VN")); v != "" {
		h, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid REPORT_HOUR_VN %q: %w", v, err)
		}
		cfg.ReportHourVN = h
	}
	if v := strings.TrimSpace(os.Getenv("TOKEN_DEFAULT_TTL_DAYS")); v != "" {
		d, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid TOKEN_DEFAULT_TTL_DAYS %q: %w", v, err)
		}
		cfg.TokenDefaultTTLDays = d
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks bounds and required URL formats.
func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port %d out of range [1, 65535]", c.Port)
	}
	u, err := url.Parse(c.BridgeBaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid BRIDGE_BASE_URL %q", c.BridgeBaseURL)
	}
	if c.SyncIntervalSec < 1 || c.SyncIntervalSec > 3600 {
		return fmt.Errorf("sync_interval_sec %d out of range [1, 3600]", c.SyncIntervalSec)
	}
	if c.RateLimitRPM < 1 || c.RateLimitRPM > 100000 {
		return fmt.Errorf("rate_limit_rpm %d out of range [1, 100000]", c.RateLimitRPM)
	}
	if strings.TrimSpace(c.BridgeAPIKey) == "" {
		return fmt.Errorf("BRIDGE_API_KEY must not be empty")
	}
	if c.SMTPPort < 0 || c.SMTPPort > 65535 {
		return fmt.Errorf("smtp_port %d out of range [0, 65535]", c.SMTPPort)
	}
	if c.ReportHourVN < 0 || c.ReportHourVN > 23 {
		return fmt.Errorf("report_hour_vn %d out of range [0, 23]", c.ReportHourVN)
	}
	if c.TokenDefaultTTLDays < 0 || c.TokenDefaultTTLDays > 365 {
		return fmt.Errorf("token_default_ttl_days %d out of range [0, 365]", c.TokenDefaultTTLDays)
	}
	if db := strings.TrimSpace(c.DatabaseURL); db != "" {
		if !strings.HasPrefix(db, "postgres://") && !strings.HasPrefix(db, "postgresql://") {
			return fmt.Errorf("invalid DatabaseURL scheme (must be postgres:// or postgresql://)")
		}
	}
	return nil
}

// String implements fmt.Stringer while masking secret API keys, SMTP credentials, and DB DSN.
func (c Config) String() string {
	dbDisplay := ""
	if strings.TrimSpace(c.DatabaseURL) != "" {
		dbDisplay = "[REDACTED]"
	}
	smtpPassDisplay := ""
	if c.SMTPPassword != "" {
		smtpPassDisplay = "[REDACTED]"
	}
	return fmt.Sprintf(
		"Config{Port:%d, BridgeBaseURL:%q, BridgeAPIKey:[REDACTED], ERPAPIKey:[REDACTED], EncryptionKey:[REDACTED], RequireAPIKey:%v, RateLimitRPM:%d, SyncIntervalSec:%d, DataFilePath:%q, DatabaseURL:%q, LogLevel:%q, SMTPHost:%q, SMTPPort:%d, SMTPUsername:%q, SMTPPassword:%q, SMTPFrom:%q, ReportRecipientEmail:%q, ReportHourVN:%d, TokenDefaultTTLDays:%d}",
		c.Port, c.BridgeBaseURL, c.RequireAPIKey, c.RateLimitRPM, c.SyncIntervalSec, c.DataFilePath, dbDisplay, c.LogLevel,
		c.SMTPHost, c.SMTPPort, c.SMTPUsername, smtpPassDisplay, c.SMTPFrom, c.ReportRecipientEmail, c.ReportHourVN, c.TokenDefaultTTLDays,
	)
}
