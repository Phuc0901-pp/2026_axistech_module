package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

const migrationsRelDir = "../../../../db/migrations"

func listMigrationFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(migrationsRelDir)
	if err != nil {
		t.Fatalf("read migrations dir %s: %v", migrationsRelDir, err)
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatalf("no .sql migrations found in %s", migrationsRelDir)
	}
	return files
}

func TestMigrationSQLStaticValidation(t *testing.T) {
	files := listMigrationFiles(t)
	prefixRe := regexp.MustCompile(`^(\d{3})_`)
	createTableRe := regexp.MustCompile(`(?i)^\s*CREATE\s+(?:(?:TEMP|TEMPORARY|UNLOGGED)\s+)?TABLE\b`)
	createIndexRe := regexp.MustCompile(`(?i)^\s*CREATE\s+(?:UNIQUE\s+)?INDEX\b`)
	createSchemaRe := regexp.MustCompile(`(?i)^\s*CREATE\s+SCHEMA\b`)
	createFuncRe := regexp.MustCompile(`(?i)^\s*CREATE\s+(?:OR\s+REPLACE\s+)?FUNCTION\b`)
	createExtRe := regexp.MustCompile(`(?i)^\s*CREATE\s+EXTENSION\b`)

	for i, name := range files {
		m := prefixRe.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("migration %q missing 3-digit numeric prefix", name)
			continue
		}
		num, err := strconv.Atoi(m[1])
		if err != nil {
			t.Errorf("migration %q invalid numeric prefix: %v", name, err)
			continue
		}
		if want := i + 1; num != want {
			t.Errorf("migration %q has prefix %03d, want sequential %03d", name, num, want)
		}

		fullPath := filepath.Join(migrationsRelDir, name)
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			t.Errorf("read migration %s: %v", name, err)
			continue
		}
		if !utf8.Valid(raw) {
			t.Errorf("migration %s is not valid UTF-8", name)
		}
		text := string(raw)
		if strings.TrimSpace(text) == "" {
			t.Errorf("migration %s is empty", name)
			continue
		}

		for lineIdx, line := range strings.Split(text, "\n") {
			code := line
			if commentAt := strings.Index(code, "--"); commentAt >= 0 {
				code = code[:commentAt]
			}
			upper := strings.ToUpper(strings.TrimSpace(code))
			if upper == "" {
				continue
			}
			switch {
			case createTableRe.MatchString(code), createIndexRe.MatchString(code), createSchemaRe.MatchString(code), createExtRe.MatchString(code):
				if !strings.Contains(upper, "IF NOT EXISTS") {
					t.Errorf("%s:%d non-idempotent DDL missing IF NOT EXISTS: %s", name, lineIdx+1, strings.TrimSpace(line))
				}
			case createFuncRe.MatchString(code):
				if !strings.Contains(upper, "OR REPLACE") {
					t.Errorf("%s:%d non-idempotent CREATE FUNCTION missing OR REPLACE: %s", name, lineIdx+1, strings.TrimSpace(line))
				}
			}
		}
	}
}

func TestPostgresMirrorIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Bootstrap pool applies migrations before NewPostgresMirror ensures ops.* governance tables.
	bootPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect bootstrap pool: %v", err)
	}
	if err := bootPool.Ping(ctx); err != nil {
		bootPool.Close()
		t.Fatalf("ping bootstrap pool: %v", err)
	}

	files := listMigrationFiles(t)
	for pass := 1; pass <= 2; pass++ {
		for _, name := range files {
			raw, err := os.ReadFile(filepath.Join(migrationsRelDir, name))
			if err != nil {
				bootPool.Close()
				t.Fatalf("read migration %s: %v", name, err)
			}
			if _, err := bootPool.Exec(ctx, string(raw)); err != nil {
				bootPool.Close()
				t.Fatalf("apply migration %s (pass %d): %v", name, pass, err)
			}
		}
	}
	bootPool.Close()

	pgMirror, err := NewPostgresMirror(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPostgresMirror: %v", err)
	}
	defer pgMirror.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	orgID := "it-org-" + suffix
	projID := "it-proj-" + suffix
	devID := "it-dev-" + suffix
	cmpID := "it-cmp-" + suffix
	modTok := "it-mod-" + suffix

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = pgMirror.pool.Exec(cleanCtx, `DELETE FROM ops.composite_compare_history WHERE id = $1`, cmpID)
		_, _ = pgMirror.pool.Exec(cleanCtx, `DELETE FROM telemetry.forecast_bundles WHERE project_id = $1`, projID)
		_, _ = pgMirror.pool.Exec(cleanCtx, `DELETE FROM telemetry.device_snapshots WHERE device_id = $1`, devID)
		_, _ = pgMirror.pool.Exec(cleanCtx, `DELETE FROM core.projects WHERE id = $1`, projID)
		_, _ = pgMirror.pool.Exec(cleanCtx, `DELETE FROM core.organisations WHERE id = $1`, orgID)
	})

	now := time.Now().UTC().Truncate(time.Second)
	temp := 28.5
	fcTemp := 29.0
	diff := 0.5
	pct := 1.75
	lat, lon := 11.69, 106.84

	in := persistedSnapshot{
		Projects: []domain.Project{{
			ID:           projID,
			Name:         "Integration Test Farm",
			Organisation: domain.Organisation{ID: orgID, Name: "IT Org", SchemaName: "tbncorp"},
		}},
		Devices: map[string][]domain.Device{
			projID: {{
				ID:          devID,
				ExternalID:  "ext-" + suffix,
				Name:        "Weather Station IT",
				SourceCode:  "weather",
				CommType:    "4G",
				Active:      true,
				Coordinates: &domain.Coordinates{Latitude: lat, Longitude: lon},
			}},
		},
		Snapshots: map[string][]domain.DeviceSnapshot{
			projID: {{
				DeviceID:           devID,
				ExternalID:         "ext-" + suffix,
				SourceCode:         "weather",
				Status:             "LIVE",
				LatestTimestampUTC: &now,
				Readings: []domain.TelemetryReading{{
					DeviceID: devID, Metric: "temperature", Value: &temp, Unit: "°C", TimestampUTC: now,
				}},
			}},
		},
		Forecasts: map[string]*domain.ProjectForecastBundle{
			projID: {
				ProjectID: projID,
				MetNorway: domain.WeatherForecastReport{
					Provider:     "MET Norway",
					Status:       "CONNECTED",
					Location:     &domain.ForecastLocation{Name: "IT Field", Latitude: &lat, Longitude: &lon, TimeZone: "Asia/Ho_Chi_Minh"},
					UpdatedAtUTC: &now,
					Steps: []domain.ForecastStep{{
						TimeUTC: now.Add(time.Hour), IntervalHours: 1, Temperature: &fcTemp, Symbol: "clearsky_day",
					}},
				},
			},
		},
		CompositeCompareHistory: []domain.CompositeCompareRecord{{
			ID: cmpID, ModuleToken: modTok,
			SourceA: "dev:" + devID, SourceAName: "Weather Station IT", MetricA: "temperature",
			SourceB: "fc:met", SourceBName: "MET Norway", MetricB: "temperature",
			DeviceTimeUTC: now.Format(time.RFC3339), ForecastTimeUTC: now.Add(time.Hour).Format(time.RFC3339),
			ValueA: &temp, UnitA: "°C", ValueB: &fcTemp, UnitB: "°C",
			AbsDiff: diff, PctDiff: pct, RecordedAtUTC: now,
		}},
	}

	if err := pgMirror.SyncSnapshot(ctx, in); err != nil {
		t.Fatalf("SyncSnapshot: %v", err)
	}

	got, err := pgMirror.LoadSnapshot(ctx)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}

	foundProj := false
	for _, p := range got.Projects {
		if p.ID == projID && p.Organisation.ID == orgID {
			foundProj = true
		}
	}
	if !foundProj {
		t.Fatalf("project %s not found after round-trip", projID)
	}
	if len(got.Devices[projID]) != 1 || got.Devices[projID][0].ID != devID {
		t.Fatalf("device round-trip mismatch: %+v", got.Devices[projID])
	}
	if len(got.Snapshots[projID]) != 1 || len(got.Snapshots[projID][0].Readings) != 1 || got.Snapshots[projID][0].Readings[0].Value == nil || *got.Snapshots[projID][0].Readings[0].Value != temp {
		t.Fatalf("snapshot reading round-trip mismatch: %+v", got.Snapshots[projID])
	}
	fc := got.Forecasts[projID]
	if fc == nil || len(fc.MetNorway.Steps) != 1 || fc.MetNorway.Steps[0].Temperature == nil || *fc.MetNorway.Steps[0].Temperature != fcTemp {
		t.Fatalf("forecast step round-trip mismatch: %+v", fc)
	}
	foundCmp := false
	for _, rec := range got.CompositeCompareHistory {
		if rec.ID == cmpID && rec.ModuleToken == modTok && rec.AbsDiff == diff {
			foundCmp = true
		}
	}
	if !foundCmp {
		t.Fatalf("composite compare record %s not found after round-trip", cmpID)
	}

	const workers = 10
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			var one int
			if err := pgMirror.pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
				errCh <- fmt.Errorf("worker %d SELECT 1: %w", idx, err)
				return
			}
			if _, err := pgMirror.LoadSnapshot(ctx); err != nil {
				errCh <- fmt.Errorf("worker %d LoadSnapshot: %w", idx, err)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}
