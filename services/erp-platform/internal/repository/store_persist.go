package repository

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

// EnableAsyncPersist starts the debounced background persistence worker so mutations release s.mu before I/O.
func (s *Store) EnableAsyncPersist() {
	s.mu.Lock()
	if s.persistStarted {
		s.mu.Unlock()
		return
	}
	s.persistStarted = true
	s.persistCh = make(chan struct{}, 1)
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	s.mu.Unlock()
	go s.persistLoop()
}

func (s *Store) persistLoop() {
	defer close(s.doneCh)
	var timer *time.Timer
	var timerC <-chan time.Time
	for {
		select {
		case <-s.stopCh:
			if timer != nil {
				timer.Stop()
			}
			_ = s.Flush()
			return
		case <-s.persistCh:
			if timer == nil {
				timer = time.NewTimer(250 * time.Millisecond)
				timerC = timer.C
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(250 * time.Millisecond)
			}
		case <-timerC:
			timer = nil
			timerC = nil
			if err := s.Flush(); err != nil {
				slog.Warn("Store async persist failed", "error", err.Error())
			}
		}
	}
}

func (s *Store) cloneSnapshotLocked() persistedSnapshot {
	readings := make(map[string][]domain.TelemetryReading, len(s.readings))
	for k, v := range s.readings {
		readings[k] = append([]domain.TelemetryReading(nil), v...)
	}
	devices := make(map[string][]domain.Device, len(s.devices))
	for k, v := range s.devices {
		devices[k] = append([]domain.Device(nil), v...)
	}
	snapshots := make(map[string][]domain.DeviceSnapshot, len(s.snapshots))
	for k, v := range s.snapshots {
		snapshots[k] = append([]domain.DeviceSnapshot(nil), v...)
	}
	fields := make(map[string][]domain.FieldLocation, len(s.fields))
	for k, v := range s.fields {
		fields[k] = append([]domain.FieldLocation(nil), v...)
	}
	assets := make(map[string][]domain.EquipmentAsset, len(s.assets))
	for k, v := range s.assets {
		assets[k] = append([]domain.EquipmentAsset(nil), v...)
	}
	policies := make(map[string][]domain.AlertPolicy, len(s.policies))
	for k, v := range s.policies {
		policies[k] = append([]domain.AlertPolicy(nil), v...)
	}
	alertHistory := make(map[string][]domain.AlertHistoryItem, len(s.alertHistory))
	for k, v := range s.alertHistory {
		alertHistory[k] = append([]domain.AlertHistoryItem(nil), v...)
	}
	providers := make(map[string][]domain.ProviderConnection, len(s.providers))
	for k, v := range s.providers {
		providers[k] = append([]domain.ProviderConnection(nil), v...)
	}
	exTokens := make(map[string][]domain.ExchangeTokenInfo, len(s.exchangeTokens))
	for k, v := range s.exchangeTokens {
		exTokens[k] = append([]domain.ExchangeTokenInfo(nil), v...)
	}
	weatherRows := make(map[string][]domain.WeatherExchangeRow, len(s.weatherRows))
	for k, v := range s.weatherRows {
		weatherRows[k] = append([]domain.WeatherExchangeRow(nil), v...)
	}
	forecasts := make(map[string]*domain.ProjectForecastBundle, len(s.forecasts))
	for k, v := range s.forecasts {
		forecasts[k] = v
	}
	incidents := make(map[string]domain.Incident, len(s.incidents))
	for k, v := range s.incidents {
		incidents[k] = v
	}
	return persistedSnapshot{
		Projects:                append([]domain.Project(nil), s.projects...),
		Devices:                 devices,
		Snapshots:               snapshots,
		Readings:                readings,
		Fields:                  fields,
		Assets:                  assets,
		Policies:                policies,
		AlertHistory:            alertHistory,
		Providers:               providers,
		ExchangeTokens:          exTokens,
		WeatherRows:             weatherRows,
		Forecasts:               forecasts,
		Incidents:               incidents,
		AuditLog:                append([]domain.AuditEntry(nil), s.auditLog...),
		SyncStatus:              s.syncStatus,
		SavedComposites:         append([]domain.SavedCompositeModule(nil), s.savedComposites...),
		AlertThresholds:         append([]domain.ModuleAlertThreshold(nil), s.alertThresholds...),
		ModuleUsers:             append([]domain.ModuleUserAccount(nil), s.moduleUsers...),
		CompositeCompareHistory: append([]domain.CompositeCompareRecord(nil), s.compositeCompareHistory...),
	}
}

// Flush synchronously writes a cloned snapshot to Postgres and encrypted JSON storage without holding s.mu during I/O.
func (s *Store) Flush() error {
	s.mu.RLock()
	snap := s.cloneSnapshotLocked()
	pg := s.pgMirror
	fp := s.filePath
	cipher := s.cipher
	s.mu.RUnlock()

	if pg == nil && fp == "" {
		return nil
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()

	var firstErr error
	if pg != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := pg.SyncSnapshot(ctx, snap); err != nil {
			firstErr = err
		}
		cancel()
	}
	if fp != "" {
		data, err := json.MarshalIndent(snap, "", "  ")
		if err != nil {
			return err
		}
		if cipher != nil {
			data, err = cipher.EncryptEnvelope(data)
			if err != nil {
				return err
			}
		}
		dir := filepath.Dir(fp)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		tmp := fp + ".tmp"
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, fp); err != nil {
			return err
		}
	}
	return firstErr
}

// Close stops the background persistence worker and flushes any pending state synchronously.
func (s *Store) Close() {
	s.closeOnce.Do(func() {
		s.mu.RLock()
		started := s.persistStarted
		stopCh := s.stopCh
		doneCh := s.doneCh
		s.mu.RUnlock()
		if started {
			close(stopCh)
			<-doneCh
		} else {
			_ = s.Flush()
		}
	})
}
