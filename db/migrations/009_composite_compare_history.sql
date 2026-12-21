-- Migration 009: Persist time-aligned composite comparison history (Device vs Forecast)
CREATE TABLE IF NOT EXISTS ops.composite_compare_history (
    id                 TEXT PRIMARY KEY,
    module_token       TEXT NOT NULL,
    source_a           TEXT NOT NULL DEFAULT '',
    source_a_name      TEXT NOT NULL DEFAULT '',
    metric_a           TEXT NOT NULL,
    source_b           TEXT NOT NULL DEFAULT '',
    source_b_name      TEXT NOT NULL DEFAULT '',
    metric_b           TEXT NOT NULL,
    device_time_utc    TIMESTAMPTZ NOT NULL,
    forecast_time_utc  TIMESTAMPTZ NOT NULL,
    value_a            DOUBLE PRECISION,
    unit_a             TEXT NOT NULL DEFAULT '',
    value_b            DOUBLE PRECISION,
    unit_b             TEXT NOT NULL DEFAULT '',
    abs_diff           DOUBLE PRECISION NOT NULL DEFAULT 0,
    pct_diff           DOUBLE PRECISION NOT NULL DEFAULT 0,
    missing            BOOLEAN NOT NULL DEFAULT FALSE,
    recorded_at_utc    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_composite_compare_history_token_time
    ON ops.composite_compare_history (module_token, forecast_time_utc DESC);
