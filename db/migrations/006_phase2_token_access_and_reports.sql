-- ISO/IEC 27001 Phase 2 Token Rotation Policy, API Access Telemetry & Email Report Logs (Zero Plaintext Secrets)
CREATE TABLE IF NOT EXISTS compliance.token_rotation_policy (
    id                  integer PRIMARY KEY CHECK (id = 1),
    generation          integer NOT NULL DEFAULT 1,
    rotation_salt       text NOT NULL DEFAULT '',
    ttl_days            integer NOT NULL DEFAULT 7 CHECK (ttl_days >= 0),
    auto_rotate_enabled boolean NOT NULL DEFAULT true,
    rotated_at_utc      timestamptz NOT NULL DEFAULT now(),
    next_rotation_utc   timestamptz,
    updated_by          text NOT NULL DEFAULT 'system',
    updated_at          timestamptz NOT NULL DEFAULT now()
);

INSERT INTO compliance.token_rotation_policy (
    id,
    generation,
    ttl_days,
    auto_rotate_enabled,
    next_rotation_utc
)
VALUES (
    1,
    1,
    7,
    true,
    now() + interval '7 days'
)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS compliance.token_rotation_history (
    id              text PRIMARY KEY,
    generation      integer NOT NULL,
    trigger_type    text NOT NULL CHECK (trigger_type IN ('MANUAL', 'AUTO_TTL', 'BOOTSTRAP')),
    actor           text NOT NULL,
    reason          text NOT NULL DEFAULT '',
    rotated_at_utc  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS compliance.api_access_devices (
    device_key         text PRIMARY KEY,
    mac_address        text NOT NULL DEFAULT '',
    mac_source         text NOT NULL DEFAULT 'INTERNET_FINGERPRINT',
    device_fingerprint text NOT NULL DEFAULT '',
    client_ip          text NOT NULL DEFAULT '',
    user_agent         text NOT NULL DEFAULT '',
    device_label       text NOT NULL DEFAULT '',
    access_count       bigint NOT NULL DEFAULT 1,
    page_hits          bigint NOT NULL DEFAULT 0,
    api_hits           bigint NOT NULL DEFAULT 0,
    denied_hits        bigint NOT NULL DEFAULT 0,
    last_resource      text NOT NULL DEFAULT '',
    last_resource_type text NOT NULL DEFAULT 'API_DATA',
    first_seen_utc     timestamptz NOT NULL DEFAULT now(),
    last_seen_utc      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS compliance.api_access_logs (
    id                 text PRIMARY KEY,
    device_key         text NOT NULL,
    mac_address        text NOT NULL DEFAULT '',
    mac_source         text NOT NULL DEFAULT 'INTERNET_FINGERPRINT',
    device_fingerprint text NOT NULL DEFAULT '',
    client_ip          text NOT NULL DEFAULT '',
    device_label       text NOT NULL DEFAULT '',
    resource_type      text NOT NULL CHECK (resource_type IN ('API_PAGE', 'API_DATA')),
    resource_path      text NOT NULL,
    resource_name      text NOT NULL DEFAULT '',
    token_generation   integer NOT NULL DEFAULT 1,
    http_status        integer NOT NULL DEFAULT 200,
    accessed_at_utc    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS compliance.email_report_logs (
    id              text PRIMARY KEY,
    recipient_email text NOT NULL,
    report_date_vn  text NOT NULL,
    delivery_mode   text NOT NULL CHECK (delivery_mode IN ('DRY_RUN_PREVIEW', 'SMTP_SENT', 'SMTP_FAILED')),
    total_hits      integer NOT NULL DEFAULT 0,
    page_hits       integer NOT NULL DEFAULT 0,
    api_hits        integer NOT NULL DEFAULT 0,
    unique_devices  integer NOT NULL DEFAULT 0,
    subject         text NOT NULL,
    body_html       text NOT NULL,
    error_message   text NOT NULL DEFAULT '',
    sent_at_utc     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_compliance_rot_hist_ts
    ON compliance.token_rotation_history (rotated_at_utc DESC);

CREATE INDEX IF NOT EXISTS idx_compliance_access_devices_last
    ON compliance.api_access_devices (last_seen_utc DESC);

CREATE INDEX IF NOT EXISTS idx_compliance_access_logs_ts
    ON compliance.api_access_logs (accessed_at_utc DESC);

CREATE INDEX IF NOT EXISTS idx_compliance_email_reports_ts
    ON compliance.email_report_logs (sent_at_utc DESC);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agtech_erp_app') THEN
        GRANT SELECT, INSERT, UPDATE ON
            compliance.token_rotation_policy,
            compliance.token_rotation_history,
            compliance.api_access_devices,
            compliance.api_access_logs,
            compliance.email_report_logs
        TO agtech_erp_app;
    END IF;
END;
$$;
