package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

var epochGuardCutoff = time.Date(1971, 1, 1, 0, 0, 0, 0, time.UTC)

// PostgresMirror persists ERP domain state into the ISO 4-schema PostgreSQL 16 database.
type PostgresMirror struct {
	pool *pgxpool.Pool
}

// NewPostgresMirror opens a bounded pgxpool connection pool and verifies connectivity.
func NewPostgresMirror(ctx context.Context, dsn string) (*PostgresMirror, error) {
	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	cfg.MaxConns = 12
	cfg.MinConns = 1
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.HealthCheckPeriod = 1 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	m := &PostgresMirror{pool: pool}
	if err := m.ensureGovernanceTables(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure governance tables: %w", err)
	}
	return m, nil
}

func (m *PostgresMirror) ensureGovernanceTables(ctx context.Context) error {
	if m == nil || m.pool == nil {
		return nil
	}
	ddl := `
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
ALTER TABLE ops.saved_composite_modules
    ADD COLUMN IF NOT EXISTS compare_pairs JSONB NOT NULL DEFAULT '[]'::jsonb;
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
ALTER TABLE ops.module_users
    ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT TRUE;
CREATE INDEX IF NOT EXISTS idx_module_users_status_created
    ON ops.module_users (status, created_at_utc DESC);
CREATE INDEX IF NOT EXISTS idx_module_users_activation_hash
    ON ops.module_users (activation_token_hash)
    WHERE activation_token_hash <> '';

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
`
	_, err := m.pool.Exec(ctx, ddl)
	return err
}

func marshalJSONArray[T any](items []T) []byte {
	if items == nil {
		return []byte("[]")
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return []byte("[]")
	}
	return raw
}

func (m *PostgresMirror) Close() {
	if m != nil && m.pool != nil {
		m.pool.Close()
	}
}

func (m *PostgresMirror) Healthy(ctx context.Context) bool {
	if m == nil || m.pool == nil {
		return false
	}
	return m.pool.Ping(ctx) == nil
}

func sanitizeTimestampPtr(ts *time.Time) *time.Time {
	if ts == nil || !ts.After(epochGuardCutoff) {
		return nil
	}
	u := ts.UTC()
	return &u
}

func sanitizeWGS84(c *domain.Coordinates) (*float64, *float64) {
	if c == nil {
		return nil, nil
	}
	if c.Latitude < -90 || c.Latitude > 90 || c.Longitude < -180 || c.Longitude > 180 {
		return nil, nil
	}
	lat := c.Latitude
	lon := c.Longitude
	return &lat, &lon
}

// LoadSnapshot hydrates persisted projects, devices, snapshots, forecasts, incidents & audit chain from PostgreSQL.
func (m *PostgresMirror) LoadSnapshot(ctx context.Context) (persistedSnapshot, error) {
	snap := persistedSnapshot{
		Devices:        make(map[string][]domain.Device),
		Snapshots:      make(map[string][]domain.DeviceSnapshot),
		Readings:       make(map[string][]domain.TelemetryReading),
		Fields:         make(map[string][]domain.FieldLocation),
		Assets:         make(map[string][]domain.EquipmentAsset),
		Policies:       make(map[string][]domain.AlertPolicy),
		AlertHistory:   make(map[string][]domain.AlertHistoryItem),
		Providers:      make(map[string][]domain.ProviderConnection),
		ExchangeTokens: make(map[string][]domain.ExchangeTokenInfo),
		WeatherRows:    make(map[string][]domain.WeatherExchangeRow),
		Forecasts:      make(map[string]*domain.ProjectForecastBundle),
		Incidents:      make(map[string]domain.Incident),
		SyncStatus:     domain.SyncStatus{BridgeHealth: "POSTGRES_HYDRATED"},
	}

	projRows, err := m.pool.Query(ctx, `
		SELECT p.id, p.name, COALESCE(o.id, ''), COALESCE(o.name, ''), COALESCE(o.schema_name, 'tbncorp')
		FROM core.projects p
		LEFT JOIN core.organisations o ON o.id = p.organisation_id
		ORDER BY p.name ASC
	`)
	if err != nil {
		return snap, err
	}
	defer projRows.Close()
	for projRows.Next() {
		var p domain.Project
		if err := projRows.Scan(&p.ID, &p.Name, &p.Organisation.ID, &p.Organisation.Name, &p.Organisation.SchemaName); err != nil {
			return snap, err
		}
		snap.Projects = append(snap.Projects, p)
	}

	devRows, err := m.pool.Query(ctx, `
		SELECT id, project_id, external_id, name, source_code, comm_type, active, latitude, longitude, metadata
		FROM core.devices ORDER BY name ASC
	`)
	if err == nil {
		defer devRows.Close()
		for devRows.Next() {
			var d domain.Device
			var projID string
			var lat, lon *float64
			var metaRaw []byte
			if scanErr := devRows.Scan(&d.ID, &projID, &d.ExternalID, &d.Name, &d.SourceCode, &d.CommType, &d.Active, &lat, &lon, &metaRaw); scanErr == nil {
				if lat != nil && lon != nil {
					d.Coordinates = &domain.Coordinates{Latitude: *lat, Longitude: *lon}
				}
				snap.Devices[projID] = append(snap.Devices[projID], d)
			}
		}
	}

	snapRows, err := m.pool.Query(ctx, `
		SELECT project_id, device_id, external_id, source_code, status, latest_timestamp_utc, readings_json, metadata
		FROM telemetry.device_snapshots
	`)
	if err == nil {
		defer snapRows.Close()
		for snapRows.Next() {
			var projID string
			var s domain.DeviceSnapshot
			var readingsRaw, metaRaw []byte
			if scanErr := snapRows.Scan(&projID, &s.DeviceID, &s.ExternalID, &s.SourceCode, &s.Status, &s.LatestTimestampUTC, &readingsRaw, &metaRaw); scanErr == nil {
				_ = json.Unmarshal(readingsRaw, &s.Readings)
				_ = json.Unmarshal(metaRaw, &s.Metadata)
				snap.Snapshots[projID] = append(snap.Snapshots[projID], s)
			}
		}
	}

	fcRows, err := m.pool.Query(ctx, `SELECT project_id, bundle_json FROM telemetry.forecast_bundles`)
	if err == nil {
		defer fcRows.Close()
		for fcRows.Next() {
			var projID string
			var raw []byte
			if scanErr := fcRows.Scan(&projID, &raw); scanErr == nil {
				var bundle domain.ProjectForecastBundle
				if json.Unmarshal(raw, &bundle) == nil {
					snap.Forecasts[projID] = &bundle
				}
			}
		}
	}

	fldRows, err := m.pool.Query(ctx, `SELECT id, project_id, name, category, address, sites_geojson FROM core.fields`)
	if err == nil {
		defer fldRows.Close()
		for fldRows.Next() {
			var f domain.FieldLocation
			var sitesRaw []byte
			if scanErr := fldRows.Scan(&f.ID, &f.ProjectID, &f.Name, &f.Category, &f.Address, &sitesRaw); scanErr == nil {
				_ = json.Unmarshal(sitesRaw, &f.Sites)
				snap.Fields[f.ProjectID] = append(snap.Fields[f.ProjectID], f)
			}
		}
	}

	incRows, err := m.pool.Query(ctx, `
		SELECT id, project_id, policy_name, device_id, device_name, severity, status, message, acknowledged_by, resolved_by, created_at_utc, updated_at_utc
		FROM ops.incidents
	`)
	if err == nil {
		defer incRows.Close()
		for incRows.Next() {
			var inc domain.Incident
			var statusStr string
			if scanErr := incRows.Scan(&inc.ID, &inc.ProjectID, &inc.PolicyName, &inc.DeviceID, &inc.DeviceName, &inc.Severity, &statusStr, &inc.Message, &inc.AcknowledgedBy, &inc.ResolvedBy, &inc.CreatedAtUTC, &inc.UpdatedAtUTC); scanErr == nil {
				inc.Status = domain.IncidentStatus(statusStr)
				snap.Incidents[inc.ID] = inc
			}
		}
	}

	audRows, err := m.pool.Query(ctx, `
		SELECT event_id, timestamp_utc, actor, action, resource_type, resource_id, correlation_id, prev_hash, entry_hash, details
		FROM compliance.audit_log
		ORDER BY seq_id ASC
		LIMIT 1000
	`)
	if err == nil {
		defer audRows.Close()
		for audRows.Next() {
			var e domain.AuditEntry
			if scanErr := audRows.Scan(&e.ID, &e.TimestampUTC, &e.Actor, &e.Action, &e.ResourceType, &e.ResourceID, &e.CorrelationID, &e.PrevHash, &e.EntryHash, &e.Details); scanErr == nil {
				e.PrevHash = strings.TrimSpace(e.PrevHash)
				e.EntryHash = strings.TrimSpace(e.EntryHash)
				snap.AuditLog = append(snap.AuditLog, e)
			}
		}
	}

	cmpRows, err := m.pool.Query(ctx, `
		SELECT id, title, token, device_tokens, forecast_tokens, device_count, forecast_count,
		       COALESCE(compare_pairs, '[]'::jsonb), api_url, ui_url, embed_url, created_by, created_at_utc, updated_at_utc
		FROM ops.saved_composite_modules
		ORDER BY created_at_utc DESC
	`)
	if err == nil {
		defer cmpRows.Close()
		for cmpRows.Next() {
			var c domain.SavedCompositeModule
			var devRaw, fcRaw, pairRaw []byte
			if scanErr := cmpRows.Scan(&c.ID, &c.Title, &c.Token, &devRaw, &fcRaw, &c.DeviceCount, &c.ForecastCount,
				&pairRaw, &c.APIURL, &c.UIURL, &c.EmbedURL, &c.CreatedBy, &c.CreatedAtUTC, &c.UpdatedAtUTC); scanErr == nil {
				_ = json.Unmarshal(devRaw, &c.DeviceTokens)
				_ = json.Unmarshal(fcRaw, &c.ForecastTokens)
				_ = json.Unmarshal(pairRaw, &c.ComparePairs)
				snap.SavedComposites = append(snap.SavedComposites, c)
			}
		}
	}

	thrRows, err := m.pool.Query(ctx, `
		SELECT id, module_token, module_kind, module_label, metric, min_value, max_value, condition,
		       notify_email, cooldown_min, enabled, last_triggered_utc, trigger_count, created_at_utc, updated_at_utc
		FROM ops.module_alert_thresholds
		ORDER BY created_at_utc DESC
	`)
	if err == nil {
		defer thrRows.Close()
		for thrRows.Next() {
			var t domain.ModuleAlertThreshold
			if scanErr := thrRows.Scan(&t.ID, &t.ModuleToken, &t.ModuleKind, &t.ModuleLabel, &t.Metric, &t.MinValue, &t.MaxValue,
				&t.Condition, &t.NotifyEmail, &t.CooldownMin, &t.Enabled, &t.LastTriggeredUTC, &t.TriggerCount, &t.CreatedAtUTC, &t.UpdatedAtUTC); scanErr == nil {
				snap.AlertThresholds = append(snap.AlertThresholds, t)
			}
		}
	}

	usrRows, err := m.pool.Query(ctx, `
		SELECT id, module_token, module_kind, module_label, email, full_name, password_hash, must_change_password,
		       status, activation_token_hash, activation_expires_at_utc, activated_at_utc, last_login_at_utc, last_activity_at_utc, created_at_utc
		FROM ops.module_users
		ORDER BY created_at_utc DESC
	`)
	if err == nil {
		defer usrRows.Close()
		for usrRows.Next() {
			var u domain.ModuleUserAccount
			if scanErr := usrRows.Scan(&u.ID, &u.ModuleToken, &u.ModuleKind, &u.ModuleLabel, &u.Email, &u.FullName,
				&u.PasswordHash, &u.MustChangePassword, &u.Status, &u.ActivationTokenHash, &u.ActivationExpiresAtUTC,
				&u.ActivatedAtUTC, &u.LastLoginAtUTC, &u.LastActivityAtUTC, &u.CreatedAtUTC); scanErr == nil {
				snap.ModuleUsers = append(snap.ModuleUsers, u)
			}
		}
	}

	cmpHistRows, err := m.pool.Query(ctx, `
		SELECT id, module_token, source_a, source_a_name, metric_a, source_b, source_b_name, metric_b,
		       device_time_utc, forecast_time_utc, value_a, unit_a, value_b, unit_b, abs_diff, pct_diff, missing, recorded_at_utc
		FROM ops.composite_compare_history
		ORDER BY forecast_time_utc DESC
		LIMIT 20000
	`)
	if err == nil {
		defer cmpHistRows.Close()
		for cmpHistRows.Next() {
			var r domain.CompositeCompareRecord
			var devTS, fcTS time.Time
			if scanErr := cmpHistRows.Scan(&r.ID, &r.ModuleToken, &r.SourceA, &r.SourceAName, &r.MetricA, &r.SourceB, &r.SourceBName, &r.MetricB,
				&devTS, &fcTS, &r.ValueA, &r.UnitA, &r.ValueB, &r.UnitB, &r.AbsDiff, &r.PctDiff, &r.Missing, &r.RecordedAtUTC); scanErr == nil {
				r.DeviceTimeUTC = devTS.UTC().Format(time.RFC3339)
				r.ForecastTimeUTC = fcTS.UTC().Format(time.RFC3339)
				snap.CompositeCompareHistory = append(snap.CompositeCompareHistory, r)
			}
		}
	}
	return snap, nil
}

// SyncSnapshot writes current ERP entities idempotently into PostgreSQL while keeping audit_log append-only.
