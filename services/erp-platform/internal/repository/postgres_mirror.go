package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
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
func (m *PostgresMirror) SyncSnapshot(ctx context.Context, snap persistedSnapshot) error {
	if m == nil || m.pool == nil {
		return nil
	}
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, p := range snap.Projects {
		var orgID any
		if strings.TrimSpace(p.Organisation.ID) != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO core.organisations (id, name, schema_name, updated_at)
				VALUES ($1, $2, $3, now())
				ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, schema_name = EXCLUDED.schema_name, updated_at = now()
			`, p.Organisation.ID, p.Organisation.Name, p.Organisation.SchemaName); err != nil {
				return err
			}
			orgID = p.Organisation.ID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO core.projects (id, organisation_id, name, updated_at)
			VALUES ($1, $2, $3, now())
			ON CONFLICT (id) DO UPDATE SET organisation_id = EXCLUDED.organisation_id, name = EXCLUDED.name, updated_at = now()
		`, p.ID, orgID, p.Name); err != nil {
			return err
		}
	}

	for projID, devs := range snap.Devices {
		for _, d := range devs {
			lat, lon := sanitizeWGS84(d.Coordinates)
			if _, err := tx.Exec(ctx, `
				INSERT INTO core.devices (id, project_id, external_id, name, source_code, comm_type, active, latitude, longitude, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
				ON CONFLICT (id) DO UPDATE SET
					project_id = EXCLUDED.project_id, external_id = EXCLUDED.external_id, name = EXCLUDED.name,
					source_code = EXCLUDED.source_code, comm_type = EXCLUDED.comm_type, active = EXCLUDED.active,
					latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude, updated_at = now()
			`, d.ID, projID, d.ExternalID, d.Name, d.SourceCode, d.CommType, d.Active, lat, lon); err != nil {
				return err
			}
		}
	}

	for projID, flds := range snap.Fields {
		for _, f := range flds {
			sitesJSON, _ := json.Marshal(f.Sites)
			if _, err := tx.Exec(ctx, `
				INSERT INTO core.fields (id, project_id, name, category, address, sites_geojson, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, now())
				ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, category = EXCLUDED.category, address = EXCLUDED.address, sites_geojson = EXCLUDED.sites_geojson, updated_at = now()
			`, f.ID, projID, f.Name, f.Category, f.Address, sitesJSON); err != nil {
				return err
			}
		}
	}

	for projID, assets := range snap.Assets {
		for _, a := range assets {
			lat, lon := sanitizeWGS84(a.Position)
			if _, err := tx.Exec(ctx, `
				INSERT INTO core.assets (id, project_id, name, asset_type, latitude, longitude, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, now())
				ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, asset_type = EXCLUDED.asset_type, latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude, updated_at = now()
			`, a.ID, projID, a.Name, a.AssetType, lat, lon); err != nil {
				return err
			}
		}
	}

	for projID, provs := range snap.Providers {
		for _, pr := range provs {
			pid := pr.ID
			if pid == "" {
				pid = projID + ":" + pr.Code
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO core.providers (id, project_id, provider_code, name, status, updated_at)
				VALUES ($1, $2, $3, $4, $5, now())
				ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, status = EXCLUDED.status, updated_at = now()
			`, pid, projID, pr.Code, pr.Name, pr.Status); err != nil {
				return err
			}
		}
	}

	for projID, snaps := range snap.Snapshots {
		for _, s := range snaps {
			rJSON, _ := json.Marshal(s.Readings)
			mJSON, _ := json.Marshal(s.Metadata)
			ts := sanitizeTimestampPtr(s.LatestTimestampUTC)
			pw := "OFF"
			if strings.EqualFold(s.Status, "LIVE") && ts != nil {
				pw = "ON"
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO telemetry.device_snapshots (device_id, project_id, external_id, source_code, status, power_state, latest_timestamp_utc, readings_json, metadata, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
				ON CONFLICT (device_id) DO UPDATE SET
					project_id = EXCLUDED.project_id, external_id = EXCLUDED.external_id, source_code = EXCLUDED.source_code,
					status = EXCLUDED.status, power_state = EXCLUDED.power_state, latest_timestamp_utc = EXCLUDED.latest_timestamp_utc,
					readings_json = EXCLUDED.readings_json, metadata = EXCLUDED.metadata, updated_at = now()
			`, s.DeviceID, projID, s.ExternalID, s.SourceCode, s.Status, pw, ts, rJSON, mJSON); err != nil {
				return err
			}
		}
	}

	for projID, fc := range snap.Forecasts {
		if fc == nil {
			continue
		}
		bJSON, _ := json.Marshal(fc)
		var locName, tz string
		var lat, lon, elev *float64
		if fc.MetNorway.Location != nil {
			locName = fc.MetNorway.Location.Name
			tz = fc.MetNorway.Location.TimeZone
			if fc.MetNorway.Location.Latitude != nil && fc.MetNorway.Location.Longitude != nil {
				lat, lon = sanitizeWGS84(&domain.Coordinates{
					Latitude:  *fc.MetNorway.Location.Latitude,
					Longitude: *fc.MetNorway.Location.Longitude,
				})
			}
			elev = fc.MetNorway.Location.Elevation
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO telemetry.forecast_bundles (project_id, provider_code, status, location_name, latitude, longitude, elevation_m, time_zone, updated_at_utc, bundle_json, updated_at)
			VALUES ($1, 'met_norway', $2, $3, $4, $5, $6, $7, $8, $9, now())
			ON CONFLICT (project_id) DO UPDATE SET
				status = EXCLUDED.status, location_name = EXCLUDED.location_name, latitude = EXCLUDED.latitude,
				longitude = EXCLUDED.longitude, elevation_m = EXCLUDED.elevation_m, time_zone = EXCLUDED.time_zone,
				updated_at_utc = EXCLUDED.updated_at_utc, bundle_json = EXCLUDED.bundle_json, updated_at = now()
		`, projID, fc.MetNorway.Status, locName, lat, lon, elev, tz, sanitizeTimestampPtr(fc.MetNorway.UpdatedAtUTC), bJSON); err != nil {
			return err
		}
	}

	for _, inc := range snap.Incidents {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.incidents (id, project_id, policy_name, device_id, device_name, severity, status, message, acknowledged_by, resolved_by, created_at_utc, updated_at_utc)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (id) DO UPDATE SET
				status = EXCLUDED.status, severity = EXCLUDED.severity, message = EXCLUDED.message,
				acknowledged_by = EXCLUDED.acknowledged_by, resolved_by = EXCLUDED.resolved_by, updated_at_utc = EXCLUDED.updated_at_utc
		`, inc.ID, inc.ProjectID, inc.PolicyName, inc.DeviceID, inc.DeviceName, inc.Severity, string(inc.Status), inc.Message, inc.AcknowledgedBy, inc.ResolvedBy, inc.CreatedAtUTC.UTC(), inc.UpdatedAtUTC.UTC()); err != nil {
			return err
		}
	}

	for _, e := range snap.AuditLog {
		prevH := fmt.Sprintf("%-64s", e.PrevHash)
		entryH := fmt.Sprintf("%-64s", e.EntryHash)
		if _, err := tx.Exec(ctx, `
			INSERT INTO compliance.audit_log (event_id, timestamp_utc, actor, action, resource_type, resource_id, correlation_id, prev_hash, entry_hash, details)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (event_id) DO NOTHING
		`, e.ID, e.TimestampUTC.UTC(), e.Actor, e.Action, e.ResourceType, e.ResourceID, e.CorrelationID, prevH[:64], entryH[:64], e.Details); err != nil {
			return err
		}
	}

	// Migration 008 governance tables: upsert current records and prune deleted IDs atomically.
	cmpIDs := make([]string, 0, len(snap.SavedComposites))
	for _, c := range snap.SavedComposites {
		cmpIDs = append(cmpIDs, c.ID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.saved_composite_modules (
				id, title, token, device_tokens, forecast_tokens, device_count, forecast_count,
				compare_pairs, api_url, ui_url, embed_url, created_by, created_at_utc, updated_at_utc
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT (id) DO UPDATE SET
				title = EXCLUDED.title,
				token = EXCLUDED.token,
				device_tokens = EXCLUDED.device_tokens,
				forecast_tokens = EXCLUDED.forecast_tokens,
				device_count = EXCLUDED.device_count,
				forecast_count = EXCLUDED.forecast_count,
				compare_pairs = EXCLUDED.compare_pairs,
				api_url = EXCLUDED.api_url,
				ui_url = EXCLUDED.ui_url,
				embed_url = EXCLUDED.embed_url,
				created_by = EXCLUDED.created_by,
				updated_at_utc = EXCLUDED.updated_at_utc
		`, c.ID, c.Title, c.Token, marshalJSONArray(c.DeviceTokens), marshalJSONArray(c.ForecastTokens),
			c.DeviceCount, c.ForecastCount, marshalJSONArray(c.ComparePairs), c.APIURL, c.UIURL, c.EmbedURL,
			c.CreatedBy, c.CreatedAtUTC.UTC(), c.UpdatedAtUTC.UTC()); err != nil {
			return err
		}
	}
	if len(cmpIDs) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM ops.saved_composite_modules`); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `DELETE FROM ops.saved_composite_modules WHERE NOT (id = ANY($1))`, cmpIDs); err != nil {
			return err
		}
	}

	thrIDs := make([]string, 0, len(snap.AlertThresholds))
	for _, t := range snap.AlertThresholds {
		thrIDs = append(thrIDs, t.ID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.module_alert_thresholds (
				id, module_token, module_kind, module_label, metric, min_value, max_value, condition,
				notify_email, cooldown_min, enabled, last_triggered_utc, trigger_count, created_at_utc, updated_at_utc
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			ON CONFLICT (id) DO UPDATE SET
				module_token = EXCLUDED.module_token,
				module_kind = EXCLUDED.module_kind,
				module_label = EXCLUDED.module_label,
				metric = EXCLUDED.metric,
				min_value = EXCLUDED.min_value,
				max_value = EXCLUDED.max_value,
				condition = EXCLUDED.condition,
				notify_email = EXCLUDED.notify_email,
				cooldown_min = EXCLUDED.cooldown_min,
				enabled = EXCLUDED.enabled,
				last_triggered_utc = EXCLUDED.last_triggered_utc,
				trigger_count = EXCLUDED.trigger_count,
				updated_at_utc = EXCLUDED.updated_at_utc
		`, t.ID, t.ModuleToken, t.ModuleKind, t.ModuleLabel, t.Metric, t.MinValue, t.MaxValue, t.Condition,
			t.NotifyEmail, t.CooldownMin, t.Enabled, sanitizeTimestampPtr(t.LastTriggeredUTC), t.TriggerCount,
			t.CreatedAtUTC.UTC(), t.UpdatedAtUTC.UTC()); err != nil {
			return err
		}
	}
	if len(thrIDs) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM ops.module_alert_thresholds`); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `DELETE FROM ops.module_alert_thresholds WHERE NOT (id = ANY($1))`, thrIDs); err != nil {
			return err
		}
	}

	usrIDs := make([]string, 0, len(snap.ModuleUsers))
	for _, u := range snap.ModuleUsers {
		usrIDs = append(usrIDs, u.ID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.module_users (
				id, module_token, module_kind, module_label, email, full_name, password_hash, must_change_password,
				status, activation_token_hash, activation_expires_at_utc, activated_at_utc, last_login_at_utc, last_activity_at_utc, created_at_utc
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			ON CONFLICT (id) DO UPDATE SET
				module_token = EXCLUDED.module_token,
				module_kind = EXCLUDED.module_kind,
				module_label = EXCLUDED.module_label,
				email = EXCLUDED.email,
				full_name = EXCLUDED.full_name,
				password_hash = EXCLUDED.password_hash,
				must_change_password = EXCLUDED.must_change_password,
				status = EXCLUDED.status,
				activation_token_hash = EXCLUDED.activation_token_hash,
				activation_expires_at_utc = EXCLUDED.activation_expires_at_utc,
				activated_at_utc = EXCLUDED.activated_at_utc,
				last_login_at_utc = EXCLUDED.last_login_at_utc,
				last_activity_at_utc = EXCLUDED.last_activity_at_utc
		`, u.ID, u.ModuleToken, u.ModuleKind, u.ModuleLabel, u.Email, u.FullName, u.PasswordHash, u.MustChangePassword,
			u.Status, u.ActivationTokenHash, u.ActivationExpiresAtUTC.UTC(), sanitizeTimestampPtr(u.ActivatedAtUTC),
			sanitizeTimestampPtr(u.LastLoginAtUTC), sanitizeTimestampPtr(u.LastActivityAtUTC), u.CreatedAtUTC.UTC()); err != nil {
			return err
		}
	}
	if len(usrIDs) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM ops.module_users`); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `DELETE FROM ops.module_users WHERE NOT (id = ANY($1))`, usrIDs); err != nil {
			return err
		}
	}

	for _, rec := range snap.CompositeCompareHistory {
		devTS, errDev := time.Parse(time.RFC3339, rec.DeviceTimeUTC)
		fcTS, errFc := time.Parse(time.RFC3339, rec.ForecastTimeUTC)
		if errDev != nil || errFc != nil {
			continue
		}
		recorded := rec.RecordedAtUTC.UTC()
		if recorded.IsZero() {
			recorded = time.Now().UTC()
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.composite_compare_history (
				id, module_token, source_a, source_a_name, metric_a, source_b, source_b_name, metric_b,
				device_time_utc, forecast_time_utc, value_a, unit_a, value_b, unit_b, abs_diff, pct_diff, missing, recorded_at_utc
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
			ON CONFLICT (id) DO UPDATE SET
				source_a_name = EXCLUDED.source_a_name,
				source_b_name = EXCLUDED.source_b_name,
				device_time_utc = EXCLUDED.device_time_utc,
				value_a = EXCLUDED.value_a,
				unit_a = EXCLUDED.unit_a,
				value_b = EXCLUDED.value_b,
				unit_b = EXCLUDED.unit_b,
				abs_diff = EXCLUDED.abs_diff,
				pct_diff = EXCLUDED.pct_diff,
				missing = EXCLUDED.missing,
				recorded_at_utc = EXCLUDED.recorded_at_utc
		`, rec.ID, rec.ModuleToken, rec.SourceA, rec.SourceAName, rec.MetricA, rec.SourceB, rec.SourceBName, rec.MetricB,
			devTS.UTC(), fcTS.UTC(), rec.ValueA, rec.UnitA, rec.ValueB, rec.UnitB, rec.AbsDiff, rec.PctDiff, rec.Missing, recorded); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// FindUserByEmail loads an active user account from core.users for PBKDF2 authentication.
func (m *PostgresMirror) FindUserByEmail(ctx context.Context, email string) (*security.AuthUser, error) {
	if m == nil || m.pool == nil {
		return nil, nil
	}
	var u security.AuthUser
	err := m.pool.QueryRow(ctx, `
		SELECT id, email, display_name, role, password_hash, active, last_login_utc
		FROM core.users
		WHERE lower(email) = lower($1)
	`, strings.TrimSpace(email)).Scan(&u.ID, &u.Email, &u.DisplayName, &u.Role, &u.PasswordHash, &u.Active, &u.LastLoginUTC)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// RecordUserLogin updates failed login count or last_login_utc in core.users.
func (m *PostgresMirror) RecordUserLogin(ctx context.Context, email string, success bool) {
	if m == nil || m.pool == nil {
		return
	}
	if success {
		_, _ = m.pool.Exec(ctx, `
			UPDATE core.users
			SET failed_attempts = 0, last_login_utc = now(), updated_at = now()
			WHERE lower(email) = lower($1)
		`, strings.TrimSpace(email))
		return
	}
	_, _ = m.pool.Exec(ctx, `
		UPDATE core.users
		SET failed_attempts = failed_attempts + 1, updated_at = now()
		WHERE lower(email) = lower($1)
	`, strings.TrimSpace(email))
}

// LoadTokenPolicy reads the active token rotation policy from compliance.token_rotation_policy.
func (m *PostgresMirror) LoadTokenPolicy(ctx context.Context) (*security.TokenPolicyState, error) {
	if m == nil || m.pool == nil {
		return nil, nil
	}
	var p security.TokenPolicyState
	err := m.pool.QueryRow(ctx, `
		SELECT generation, rotation_salt, ttl_days, auto_rotate_enabled, rotated_at_utc, next_rotation_utc, updated_by
		FROM compliance.token_rotation_policy
		WHERE id = 1
	`).Scan(&p.Generation, &p.RotationSalt, &p.TTLDays, &p.AutoRotateEnabled, &p.RotatedAtUTC, &p.NextRotationUTC, &p.UpdatedBy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

// SaveTokenPolicy upserts the active token rotation policy into compliance.token_rotation_policy.
func (m *PostgresMirror) SaveTokenPolicy(ctx context.Context, pol security.TokenPolicyState) error {
	if m == nil || m.pool == nil {
		return nil
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO compliance.token_rotation_policy (
			id, generation, rotation_salt, ttl_days, auto_rotate_enabled, rotated_at_utc, next_rotation_utc, updated_by, updated_at
		)
		VALUES (1, $1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (id) DO UPDATE SET
			generation = EXCLUDED.generation,
			rotation_salt = EXCLUDED.rotation_salt,
			ttl_days = EXCLUDED.ttl_days,
			auto_rotate_enabled = EXCLUDED.auto_rotate_enabled,
			rotated_at_utc = EXCLUDED.rotated_at_utc,
			next_rotation_utc = EXCLUDED.next_rotation_utc,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
	`, pol.Generation, pol.RotationSalt, pol.TTLDays, pol.AutoRotateEnabled, pol.RotatedAtUTC.UTC(), sanitizeTimestampPtr(pol.NextRotationUTC), pol.UpdatedBy)
	return err
}

// InsertTokenRotationHistory appends a token rotation event to compliance.token_rotation_history.
func (m *PostgresMirror) InsertTokenRotationHistory(ctx context.Context, ev security.TokenRotationEvent) error {
	if m == nil || m.pool == nil {
		return nil
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO compliance.token_rotation_history (id, generation, trigger_type, actor, reason, rotated_at_utc)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING
	`, ev.ID, ev.Generation, ev.TriggerType, ev.Actor, ev.Reason, ev.RotatedAtUTC.UTC())
	return err
}

// ListTokenRotationHistory fetches recent token rotation events ordered newest first.
func (m *PostgresMirror) ListTokenRotationHistory(ctx context.Context, limit int) ([]security.TokenRotationEvent, error) {
	if m == nil || m.pool == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id, generation, trigger_type, actor, reason, rotated_at_utc
		FROM compliance.token_rotation_history
		ORDER BY rotated_at_utc DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]security.TokenRotationEvent, 0)
	for rows.Next() {
		var ev security.TokenRotationEvent
		if scanErr := rows.Scan(&ev.ID, &ev.Generation, &ev.TriggerType, &ev.Actor, &ev.Reason, &ev.RotatedAtUTC); scanErr == nil {
			out = append(out, ev)
		}
	}
	return out, rows.Err()
}

// UpsertAPIAccessDevice inserts or updates a tracked device record in compliance.api_access_devices.
func (m *PostgresMirror) UpsertAPIAccessDevice(ctx context.Context, dev domain.AccessDeviceRecord) error {
	if m == nil || m.pool == nil {
		return nil
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO compliance.api_access_devices (
			device_key, mac_address, mac_source, device_fingerprint, client_ip, user_agent, device_label,
			access_count, page_hits, api_hits, denied_hits, last_resource, last_resource_type, first_seen_utc, last_seen_utc
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (device_key) DO UPDATE SET
			mac_address = EXCLUDED.mac_address,
			mac_source = EXCLUDED.mac_source,
			device_fingerprint = EXCLUDED.device_fingerprint,
			client_ip = EXCLUDED.client_ip,
			user_agent = EXCLUDED.user_agent,
			device_label = EXCLUDED.device_label,
			access_count = EXCLUDED.access_count,
			page_hits = EXCLUDED.page_hits,
			api_hits = EXCLUDED.api_hits,
			denied_hits = EXCLUDED.denied_hits,
			last_resource = EXCLUDED.last_resource,
			last_resource_type = EXCLUDED.last_resource_type,
			last_seen_utc = EXCLUDED.last_seen_utc
	`, dev.DeviceKey, dev.MACAddress, dev.MACSource, dev.DeviceFingerprint, dev.ClientIP, dev.UserAgent, dev.DeviceLabel,
		dev.AccessCount, dev.PageHits, dev.APIHits, dev.DeniedHits, dev.LastResource, dev.LastResourceType, dev.FirstSeenUTC.UTC(), dev.LastSeenUTC.UTC())
	return err
}

// InsertAPIAccessLog appends an API/module access event into compliance.api_access_logs.
func (m *PostgresMirror) InsertAPIAccessLog(ctx context.Context, rec domain.AccessLogRecord) error {
	if m == nil || m.pool == nil {
		return nil
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO compliance.api_access_logs (
			id, device_key, mac_address, mac_source, device_fingerprint, client_ip, device_label,
			resource_type, resource_path, resource_name, token_generation, http_status, accessed_at_utc
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (id) DO NOTHING
	`, rec.ID, rec.DeviceKey, rec.MACAddress, rec.MACSource, rec.DeviceFingerprint, rec.ClientIP, rec.DeviceLabel,
		rec.ResourceType, rec.ResourcePath, rec.ResourceName, rec.TokenGeneration, rec.HTTPStatus, rec.AccessedAtUTC.UTC())
	return err
}

// ListAPIAccessDevices loads tracked devices ordered by most recent access.
func (m *PostgresMirror) ListAPIAccessDevices(ctx context.Context, limit int) ([]domain.AccessDeviceRecord, error) {
	if m == nil || m.pool == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	rows, err := m.pool.Query(ctx, `
		SELECT device_key, mac_address, mac_source, device_fingerprint, client_ip, user_agent, device_label,
		       access_count, page_hits, api_hits, denied_hits, last_resource, last_resource_type, first_seen_utc, last_seen_utc
		FROM compliance.api_access_devices
		ORDER BY last_seen_utc DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AccessDeviceRecord, 0)
	for rows.Next() {
		var d domain.AccessDeviceRecord
		if scanErr := rows.Scan(&d.DeviceKey, &d.MACAddress, &d.MACSource, &d.DeviceFingerprint, &d.ClientIP, &d.UserAgent, &d.DeviceLabel,
			&d.AccessCount, &d.PageHits, &d.APIHits, &d.DeniedHits, &d.LastResource, &d.LastResourceType, &d.FirstSeenUTC, &d.LastSeenUTC); scanErr == nil {
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// ListAPIAccessLogs loads recent API/module access logs ordered newest first.
func (m *PostgresMirror) ListAPIAccessLogs(ctx context.Context, limit int) ([]domain.AccessLogRecord, error) {
	if m == nil || m.pool == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 500
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id, device_key, mac_address, mac_source, device_fingerprint, client_ip, device_label,
		       resource_type, resource_path, resource_name, token_generation, http_status, accessed_at_utc
		FROM compliance.api_access_logs
		ORDER BY accessed_at_utc DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.AccessLogRecord, 0)
	for rows.Next() {
		var l domain.AccessLogRecord
		if scanErr := rows.Scan(&l.ID, &l.DeviceKey, &l.MACAddress, &l.MACSource, &l.DeviceFingerprint, &l.ClientIP, &l.DeviceLabel,
			&l.ResourceType, &l.ResourcePath, &l.ResourceName, &l.TokenGeneration, &l.HTTPStatus, &l.AccessedAtUTC); scanErr == nil {
			out = append(out, l)
		}
	}
	return out, rows.Err()
}

// InsertEmailReportLog stores a daily report record in compliance.email_report_logs.
func (m *PostgresMirror) InsertEmailReportLog(ctx context.Context, rep domain.EmailReportRecord) error {
	if m == nil || m.pool == nil {
		return nil
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO compliance.email_report_logs (
			id, recipient_email, report_date_vn, delivery_mode, total_hits, page_hits, api_hits, unique_devices,
			subject, body_html, error_message, sent_at_utc
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (id) DO NOTHING
	`, rep.ID, rep.RecipientEmail, rep.ReportDateVN, rep.DeliveryMode, rep.TotalHits, rep.PageHits, rep.APIHits, rep.UniqueDevices,
		rep.Subject, rep.BodyHTML, rep.ErrorMessage, rep.SentAtUTC.UTC())
	return err
}

// ListEmailReportLogs retrieves stored daily email report logs ordered newest first.
func (m *PostgresMirror) ListEmailReportLogs(ctx context.Context, limit int) ([]domain.EmailReportRecord, error) {
	if m == nil || m.pool == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 60
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id, recipient_email, report_date_vn, delivery_mode, total_hits, page_hits, api_hits, unique_devices,
		       subject, body_html, error_message, sent_at_utc
		FROM compliance.email_report_logs
		ORDER BY sent_at_utc DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EmailReportRecord, 0)
	for rows.Next() {
		var r domain.EmailReportRecord
		if scanErr := rows.Scan(&r.ID, &r.RecipientEmail, &r.ReportDateVN, &r.DeliveryMode, &r.TotalHits, &r.PageHits, &r.APIHits, &r.UniqueDevices,
			&r.Subject, &r.BodyHTML, &r.ErrorMessage, &r.SentAtUTC); scanErr == nil {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}
