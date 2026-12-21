-- ISO/IEC 27001 Wave 1 Hardening: DB-Backed Rate-Limit Policy & Covering/Composite Indexes
-- Zero plaintext secrets. All statements are strictly idempotent.
-- OPERATIONAL NOTE: Do NOT re-run 005_users_and_sessions.sql against live databases that have
-- already rotated administrator credentials, because 005 uses ON CONFLICT (email) DO UPDATE
-- and would overwrite the rotated core.users.password_hash back to the bootstrap hash.

CREATE TABLE IF NOT EXISTS ops.user_rate_limits (
    subject_key text PRIMARY KEY,
    role        text NOT NULL CHECK (role IN ('ADMIN', 'OPERATOR', 'VIEWER', 'API_KEY', 'ANON')),
    rpm_limit   integer NOT NULL CHECK (rpm_limit BETWEEN 1 AND 100000),
    burst_limit integer NOT NULL CHECK (burst_limit BETWEEN 1 AND 100000),
    enabled     boolean NOT NULL DEFAULT true,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

INSERT INTO ops.user_rate_limits (subject_key, role, rpm_limit, burst_limit, enabled)
VALUES
    ('role:ADMIN',    'ADMIN',    600, 120, true),
    ('role:OPERATOR', 'OPERATOR', 300,  60, true),
    ('role:VIEWER',   'VIEWER',   120,  30, true),
    ('role:API_KEY',  'API_KEY',  300,  60, true),
    ('role:ANON',     'ANON',      60,  20, true)
ON CONFLICT (subject_key) DO NOTHING;

-- Paginated access monitoring covering & composite indexes (compliance.api_access_devices)
CREATE INDEX IF NOT EXISTS idx_compliance_access_devices_last_key
    ON compliance.api_access_devices (last_seen_utc DESC, device_key)
    INCLUDE (client_ip, mac_address, device_label, access_count, page_hits, api_hits, denied_hits, last_resource, last_resource_type);

CREATE INDEX IF NOT EXISTS idx_compliance_access_devices_ip_last
    ON compliance.api_access_devices (client_ip, last_seen_utc DESC);

-- Paginated access monitoring covering & composite indexes (compliance.api_access_logs)
CREATE INDEX IF NOT EXISTS idx_compliance_access_logs_ts_id
    ON compliance.api_access_logs (accessed_at_utc DESC, id)
    INCLUDE (device_key, client_ip, resource_type, resource_path, http_status, token_generation);

CREATE INDEX IF NOT EXISTS idx_compliance_access_logs_device_ts
    ON compliance.api_access_logs (device_key, accessed_at_utc DESC);

CREATE INDEX IF NOT EXISTS idx_compliance_access_logs_type_status_ts
    ON compliance.api_access_logs (resource_type, http_status, accessed_at_utc DESC);

-- Time-series query covering & composite indexes (telemetry.readings)
CREATE INDEX IF NOT EXISTS idx_tel_readings_proj_ts_cover
    ON telemetry.readings (project_id, timestamp_utc DESC)
    INCLUDE (device_id, metric_key, depth_level, value, iso_unit);

CREATE INDEX IF NOT EXISTS idx_tel_readings_dev_ts
    ON telemetry.readings (device_id, timestamp_utc DESC, metric_key, depth_level);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agtech_erp_app') THEN
        GRANT SELECT, INSERT, UPDATE ON ops.user_rate_limits TO agtech_erp_app;
    END IF;
END;
$$;
