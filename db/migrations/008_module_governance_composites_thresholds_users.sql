-- 008: Saved composite API modules, per-module email alert thresholds, and per-API-Page user accounts (24h activation)
CREATE TABLE IF NOT EXISTS ops.saved_composite_modules (
    id              TEXT PRIMARY KEY,
    title           TEXT NOT NULL,
    token           TEXT NOT NULL UNIQUE,
    device_tokens   JSONB NOT NULL DEFAULT '[]'::jsonb,
    forecast_tokens JSONB NOT NULL DEFAULT '[]'::jsonb,
    device_count    INTEGER NOT NULL DEFAULT 0,
    forecast_count  INTEGER NOT NULL DEFAULT 0,
    compare_pairs   JSONB NOT NULL DEFAULT '[]'::jsonb,
    api_url         TEXT NOT NULL,
    ui_url          TEXT NOT NULL,
    embed_url       TEXT NOT NULL,
    created_by      TEXT NOT NULL DEFAULT 'admin',
    created_at_utc  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at_utc  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_saved_composites_created_at
    ON ops.saved_composite_modules (created_at_utc DESC);

CREATE TABLE IF NOT EXISTS ops.module_alert_thresholds (
    id                  TEXT PRIMARY KEY,
    module_token        TEXT NOT NULL,
    module_kind         TEXT NOT NULL CHECK (module_kind IN ('devices', 'forecast', 'composite')),
    module_label        TEXT NOT NULL DEFAULT '',
    metric              TEXT NOT NULL,
    min_value           DOUBLE PRECISION,
    max_value           DOUBLE PRECISION,
    condition           TEXT NOT NULL CHECK (condition IN ('in_range', 'out_of_range')),
    notify_email        TEXT NOT NULL,
    cooldown_min        INTEGER NOT NULL DEFAULT 30 CHECK (cooldown_min >= 1),
    enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    last_triggered_utc  TIMESTAMPTZ,
    trigger_count       INTEGER NOT NULL DEFAULT 0,
    created_at_utc      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at_utc      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_module_thresholds_token_enabled
    ON ops.module_alert_thresholds (module_token, enabled);

CREATE TABLE IF NOT EXISTS ops.module_users (
    id                         TEXT PRIMARY KEY,
    module_token               TEXT NOT NULL,
    module_kind                TEXT NOT NULL CHECK (module_kind IN ('devices', 'forecast', 'composite')),
    module_label               TEXT NOT NULL DEFAULT '',
    email                      TEXT NOT NULL,
    full_name                  TEXT NOT NULL DEFAULT '',
    password_hash              TEXT NOT NULL,
    must_change_password       BOOLEAN NOT NULL DEFAULT TRUE,
    status                     TEXT NOT NULL CHECK (status IN ('PENDING_ACTIVATION', 'ACTIVE', 'LOCKED', 'EXPIRED')),
    activation_token_hash      TEXT NOT NULL DEFAULT '',
    activation_expires_at_utc  TIMESTAMPTZ NOT NULL,
    activated_at_utc           TIMESTAMPTZ,
    last_login_at_utc          TIMESTAMPTZ,
    last_activity_at_utc       TIMESTAMPTZ,
    created_at_utc             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (module_token, email)
);
CREATE INDEX IF NOT EXISTS idx_module_users_status_created
    ON ops.module_users (status, created_at_utc DESC);
CREATE INDEX IF NOT EXISTS idx_module_users_activation_hash
    ON ops.module_users (activation_token_hash)
    WHERE activation_token_hash <> '';

ALTER TABLE ops.module_users
    ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE ops.saved_composite_modules
    ADD COLUMN IF NOT EXISTS compare_pairs JSONB NOT NULL DEFAULT '[]'::jsonb;

GRANT SELECT, INSERT, UPDATE, DELETE ON ops.saved_composite_modules, ops.module_alert_thresholds, ops.module_users TO PUBLIC;
