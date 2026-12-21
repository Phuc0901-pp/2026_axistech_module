package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

type persistedSnapshot struct {
	Projects       []domain.Project                      `json:"projects"`
	Devices        map[string][]domain.Device            `json:"devices"`
	Snapshots      map[string][]domain.DeviceSnapshot    `json:"snapshots"`
	Readings       map[string][]domain.TelemetryReading  `json:"readings"`
	Fields         map[string][]domain.FieldLocation     `json:"fields"`
	Assets         map[string][]domain.EquipmentAsset    `json:"assets"`
	Policies       map[string][]domain.AlertPolicy       `json:"policies"`
	AlertHistory   map[string][]domain.AlertHistoryItem  `json:"alert_history"`
	Providers      map[string][]domain.ProviderConnection  `json:"providers"`
	ExchangeTokens map[string][]domain.ExchangeTokenInfo   `json:"exchange_tokens"`
	WeatherRows    map[string][]domain.WeatherExchangeRow  `json:"weather_rows"`
	Forecasts      map[string]*domain.ProjectForecastBundle `json:"forecasts"`
	Incidents      map[string]domain.Incident              `json:"incidents"`
	AuditLog        []domain.AuditEntry           `json:"audit_log"`
	SyncStatus      domain.SyncStatus             `json:"sync_status"`
	SavedComposites []domain.SavedCompositeModule `json:"saved_composites,omitempty"`
	AlertThresholds         []domain.ModuleAlertThreshold   `json:"alert_thresholds,omitempty"`
	ModuleUsers             []domain.ModuleUserAccount      `json:"module_users,omitempty"`
	CompositeCompareHistory []domain.CompositeCompareRecord `json:"composite_compare_history,omitempty"`
}

// Store is a thread-safe in-memory ERP state store with optional atomic JSON persistence.
type Store struct {
	mu             sync.RWMutex
	filePath       string
	pgMirror       *PostgresMirror
	cipher         *security.AESCipher
	projects       []domain.Project
	devices        map[string][]domain.Device
	snapshots      map[string][]domain.DeviceSnapshot
	readings       map[string][]domain.TelemetryReading
	dedup          map[string]struct{}
	fields         map[string][]domain.FieldLocation
	assets         map[string][]domain.EquipmentAsset
	policies       map[string][]domain.AlertPolicy
	alertHistory   map[string][]domain.AlertHistoryItem
	providers      map[string][]domain.ProviderConnection
	exchangeTokens map[string][]domain.ExchangeTokenInfo
	weatherRows    map[string][]domain.WeatherExchangeRow
	forecasts      map[string]*domain.ProjectForecastBundle
	incidents      map[string]domain.Incident
	auditLog        []domain.AuditEntry
	syncStatus      domain.SyncStatus
	savedComposites []domain.SavedCompositeModule
	alertThresholds         []domain.ModuleAlertThreshold
	moduleUsers             []domain.ModuleUserAccount
	compositeCompareHistory []domain.CompositeCompareRecord
}

func NewStore(filePath string) (*Store, error) {
	return NewEncryptedStore(filePath, "")
}

func NewEncryptedStore(filePath, encryptionKey string) (*Store, error) {
	var aesCipher *security.AESCipher
	if encryptionKey != "" {
		c, err := security.NewAESCipher(encryptionKey)
		if err != nil {
			return nil, err
		}
		aesCipher = c
	}
	s := &Store{
		filePath:       filePath,
		cipher:         aesCipher,
		devices:        make(map[string][]domain.Device),
		snapshots:      make(map[string][]domain.DeviceSnapshot),
		readings:       make(map[string][]domain.TelemetryReading),
		dedup:          make(map[string]struct{}),
		fields:         make(map[string][]domain.FieldLocation),
		assets:         make(map[string][]domain.EquipmentAsset),
		policies:       make(map[string][]domain.AlertPolicy),
		alertHistory:   make(map[string][]domain.AlertHistoryItem),
		providers:      make(map[string][]domain.ProviderConnection),
		exchangeTokens: make(map[string][]domain.ExchangeTokenInfo),
		weatherRows:    make(map[string][]domain.WeatherExchangeRow),
		forecasts:      make(map[string]*domain.ProjectForecastBundle),
		incidents:      make(map[string]domain.Incident),
		syncStatus:     domain.SyncStatus{BridgeHealth: "UNKNOWN"},
	}
	if filePath != "" {
		if err := s.load(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func dedupKey(r domain.TelemetryReading) string {
	depth := 0
	if r.DepthLevel != nil {
		depth = *r.DepthLevel
	}
	return fmt.Sprintf("%s|%s|%d|%s", r.DeviceID, r.Metric, depth, r.TimestampUTC.UTC().Format(time.RFC3339Nano))
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	payload, _, err := s.cipher.DecryptEnvelope(raw)
	if err != nil {
		return err
	}
	var snap persistedSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return err
	}
	s.applySnapshotLocked(snap)
	return nil
}

func (s *Store) applySnapshotLocked(snap persistedSnapshot) {
	s.projects = snap.Projects
	if snap.Devices != nil {
		s.devices = snap.Devices
	}
	if snap.Snapshots != nil {
		s.snapshots = snap.Snapshots
	}
	if snap.Readings != nil {
		s.readings = snap.Readings
		for _, list := range s.readings {
			for _, r := range list {
				s.dedup[dedupKey(r)] = struct{}{}
			}
		}
	}
	if snap.Fields != nil {
		s.fields = snap.Fields
	}
	if snap.Assets != nil {
		s.assets = snap.Assets
	}
	if snap.Policies != nil {
		s.policies = snap.Policies
	}
	if snap.AlertHistory != nil {
		s.alertHistory = snap.AlertHistory
	}
	if snap.Providers != nil {
		s.providers = snap.Providers
	}
	if snap.ExchangeTokens != nil {
		s.exchangeTokens = snap.ExchangeTokens
	}
	if snap.WeatherRows != nil {
		s.weatherRows = snap.WeatherRows
	}
	if snap.Forecasts != nil {
		s.forecasts = snap.Forecasts
	}
	if snap.Incidents != nil {
		s.incidents = snap.Incidents
	}
	s.auditLog = snap.AuditLog
	s.syncStatus = snap.SyncStatus
	if snap.SavedComposites != nil {
		s.savedComposites = snap.SavedComposites
	}
	if snap.AlertThresholds != nil {
		s.alertThresholds = snap.AlertThresholds
	}
	if snap.ModuleUsers != nil {
		s.moduleUsers = snap.ModuleUsers
	}
	if snap.CompositeCompareHistory != nil {
		s.compositeCompareHistory = snap.CompositeCompareHistory
	}
}

// AttachPostgres binds a PostgreSQL 16 mirror and hydrates empty in-memory state from Postgres if available.
func (s *Store) AttachPostgres(ctx context.Context, mirror *PostgresMirror) error {
	if mirror == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pgMirror = mirror
	if len(s.projects) == 0 && len(s.auditLog) == 0 {
		loaded, err := mirror.LoadSnapshot(ctx)
		if err == nil && (len(loaded.Projects) > 0 || len(loaded.AuditLog) > 0) {
			s.applySnapshotLocked(loaded)
			return nil
		}
	}
	return mirror.SyncSnapshot(ctx, s.snapshotLocked())
}

func (s *Store) snapshotLocked() persistedSnapshot {
	return persistedSnapshot{
		Projects:       s.projects,
		Devices:        s.devices,
		Snapshots:      s.snapshots,
		Readings:       s.readings,
		Fields:         s.fields,
		Assets:         s.assets,
		Policies:       s.policies,
		AlertHistory:   s.alertHistory,
		Providers:      s.providers,
		ExchangeTokens: s.exchangeTokens,
		WeatherRows:    s.weatherRows,
		Forecasts:      s.forecasts,
		Incidents:      s.incidents,
		AuditLog:        s.auditLog,
		SyncStatus:      s.syncStatus,
		SavedComposites: s.savedComposites,
		AlertThresholds:         s.alertThresholds,
		ModuleUsers:             s.moduleUsers,
		CompositeCompareHistory: s.compositeCompareHistory,
	}
}

func (s *Store) persistLocked() error {
	snap := s.snapshotLocked()
	if s.pgMirror != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = s.pgMirror.SyncSnapshot(ctx, snap)
		cancel()
	}
	if s.filePath == "" {
		return nil
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	if s.cipher != nil {
		data, err = s.cipher.EncryptEnvelope(data)
		if err != nil {
			return err
		}
	}
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func (s *Store) SaveProjects(projects []domain.Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projects = append([]domain.Project(nil), projects...)
	_ = s.persistLocked()
}

func (s *Store) GetProjects() []domain.Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Project(nil), s.projects...)
}

func (s *Store) SaveProjectData(
	projectID string,
	devices []domain.Device,
	snapshots []domain.DeviceSnapshot,
	fields []domain.FieldLocation,
	assets []domain.EquipmentAsset,
	policies []domain.AlertPolicy,
	history []domain.AlertHistoryItem,
	providers []domain.ProviderConnection,
	tokens []domain.ExchangeTokenInfo,
	weatherRows []domain.WeatherExchangeRow,
) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.devices[projectID] = append([]domain.Device(nil), devices...)
	s.snapshots[projectID] = append([]domain.DeviceSnapshot(nil), snapshots...)
	s.fields[projectID] = append([]domain.FieldLocation(nil), fields...)
	s.assets[projectID] = append([]domain.EquipmentAsset(nil), assets...)
	s.policies[projectID] = append([]domain.AlertPolicy(nil), policies...)
	s.alertHistory[projectID] = append([]domain.AlertHistoryItem(nil), history...)
	s.providers[projectID] = append([]domain.ProviderConnection(nil), providers...)
	s.exchangeTokens[projectID] = append([]domain.ExchangeTokenInfo(nil), tokens...)
	s.weatherRows[projectID] = append([]domain.WeatherExchangeRow(nil), weatherRows...)

	addedReadings := 0
	for _, snap := range snapshots {
		for _, r := range snap.Readings {
			k := dedupKey(r)
			if _, exists := s.dedup[k]; !exists {
				s.dedup[k] = struct{}{}
				s.readings[projectID] = append(s.readings[projectID], r)
				addedReadings++
			}
		}
	}
	// Keep bounded reading history per project (max 60000 latest so imported CSV archives survive sync ticks)
	const maxReadingsPerProject = 60000
	if len(s.readings[projectID]) > maxReadingsPerProject {
		s.readings[projectID] = s.readings[projectID][len(s.readings[projectID])-maxReadingsPerProject:]
	}

	now := time.Now().UTC()
	for _, pol := range policies {
		if pol.Status == "ACTIVE" {
			incID := "inc-" + pol.ID
			if existing, ok := s.incidents[incID]; ok {
				// Preserve operator workflow state (ACKNOWLEDGED or RESOLVED)
				existing.PolicyName = pol.Name
				existing.Severity = pol.Priority
				existing.Message = pol.MessageTemplate
				s.incidents[incID] = existing
			} else {
				s.incidents[incID] = domain.Incident{
					ID:           incID,
					ProjectID:    projectID,
					PolicyName:   pol.Name,
					DeviceID:     pol.EntityID,
					DeviceName:   pol.DeviceName,
					Severity:     pol.Priority,
					Status:       domain.IncidentOpen,
					Message:      pol.MessageTemplate,
					CreatedAtUTC: now,
					UpdatedAtUTC: now,
				}
			}
		}
	}
	_ = s.persistLocked()
	return addedReadings
}

// BulkIngestReadings inserts historical/imported telemetry readings with deduplication and chronological sorting.
func (s *Store) BulkIngestReadings(projectID string, readings []domain.TelemetryReading) int {
	if projectID == "" || len(readings) == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dedup == nil {
		s.dedup = make(map[string]struct{})
	}
	existing := s.readings[projectID]
	added := 0
	for _, r := range readings {
		k := dedupKey(r)
		if _, exists := s.dedup[k]; !exists {
			s.dedup[k] = struct{}{}
			existing = append(existing, r)
			added++
		}
	}
	sort.Slice(existing, func(i, j int) bool {
		return existing[i].TimestampUTC.Before(existing[j].TimestampUTC)
	})
	const maxReadingsPerProject = 60000
	if len(existing) > maxReadingsPerProject {
		existing = existing[len(existing)-maxReadingsPerProject:]
	}
	s.readings[projectID] = existing
	if added > 0 {
		_ = s.persistLocked()
	}
	return added
}

func (s *Store) GetDevices(projectID string) []domain.Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.Device(nil), s.devices[projectID]...)
}

func (s *Store) GetSnapshots(projectID string) []domain.DeviceSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.DeviceSnapshot(nil), s.snapshots[projectID]...)
}

func (s *Store) GetReadings(projectID, deviceID string) []domain.TelemetryReading {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := s.readings[projectID]
	if deviceID == "" {
		return append([]domain.TelemetryReading(nil), all...)
	}
	var out []domain.TelemetryReading
	for _, r := range all {
		if r.DeviceID == deviceID || r.ExternalID == deviceID {
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) GetFields(projectID string) []domain.FieldLocation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.FieldLocation(nil), s.fields[projectID]...)
}

func (s *Store) GetAssets(projectID string) []domain.EquipmentAsset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.EquipmentAsset(nil), s.assets[projectID]...)
}

func (s *Store) GetPolicies(projectID string) []domain.AlertPolicy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.AlertPolicy(nil), s.policies[projectID]...)
}

func (s *Store) GetProviders(projectID string) []domain.ProviderConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.ProviderConnection(nil), s.providers[projectID]...)
}

func (s *Store) GetWeatherExchange(projectID string) ([]domain.ExchangeTokenInfo, []domain.WeatherExchangeRow) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.ExchangeTokenInfo(nil), s.exchangeTokens[projectID]...),
		append([]domain.WeatherExchangeRow(nil), s.weatherRows[projectID]...)
}

func (s *Store) SaveForecast(projectID string, bundle *domain.ProjectForecastBundle) {
	if bundle == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forecasts[projectID] = bundle
	_ = s.persistLocked()
}

func (s *Store) GetForecast(projectID string) *domain.ProjectForecastBundle {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.forecasts[projectID]
}

func (s *Store) GetAlertHistory(projectID string) []domain.AlertHistoryItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.AlertHistoryItem(nil), s.alertHistory[projectID]...)
}

func (s *Store) ListIncidents(projectID, status string) []domain.Incident {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.Incident
	for _, inc := range s.incidents {
		if projectID != "" && inc.ProjectID != projectID {
			continue
		}
		if status != "" && string(inc.Status) != status {
			continue
		}
		out = append(out, inc)
	}
	return out
}

func (s *Store) GetIncident(id string) (domain.Incident, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inc, ok := s.incidents[id]
	return inc, ok
}

func (s *Store) UpdateIncident(inc domain.Incident) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.incidents[inc.ID]; !ok {
		return domain.ErrNotFound
	}
	s.incidents[inc.ID] = inc
	return s.persistLocked()
}

func (s *Store) AppendAudit(entry domain.AuditEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prevHash := "GENESIS"
	if n := len(s.auditLog); n > 0 && s.auditLog[n-1].EntryHash != "" {
		prevHash = s.auditLog[n-1].EntryHash
	}
	entry.PrevHash = prevHash
	entry.EntryHash = security.ComputeAuditHash(prevHash, entry)
	s.auditLog = append(s.auditLog, entry)
	if len(s.auditLog) > 1000 {
		s.auditLog = s.auditLog[len(s.auditLog)-1000:]
	}
	_ = s.persistLocked()
}

func (s *Store) VerifyAuditChain() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return security.VerifyAuditChain(s.auditLog)
}

func (s *Store) AuditCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.auditLog)
}

func (s *Store) EncryptionEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cipher != nil
}

func (s *Store) ListAudit(limit int) []domain.AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	total := len(s.auditLog)
	if limit <= 0 || limit > total {
		limit = total
	}
	out := make([]domain.AuditEntry, 0, limit)
	for i := total - 1; i >= total-limit; i-- {
		out = append(out, s.auditLog[i])
	}
	return out
}

func (s *Store) SetSyncStatus(status domain.SyncStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncStatus = status
	_ = s.persistLocked()
}

func (s *Store) GetSyncStatus() domain.SyncStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.syncStatus
}

// Saved Composite Modules CRUD
func (s *Store) UpsertSavedComposite(item domain.SavedCompositeModule) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.savedComposites {
		if s.savedComposites[i].ID == item.ID || (item.Token != "" && s.savedComposites[i].Token == item.Token) {
			s.savedComposites[i] = item
			_ = s.persistLocked()
			return
		}
	}
	s.savedComposites = append([]domain.SavedCompositeModule{item}, s.savedComposites...)
	if len(s.savedComposites) > 200 {
		s.savedComposites = s.savedComposites[:200]
	}
	_ = s.persistLocked()
}

func (s *Store) ListSavedComposites() []domain.SavedCompositeModule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.SavedCompositeModule, len(s.savedComposites))
	copy(out, s.savedComposites)
	return out
}

func (s *Store) GetSavedCompositeByToken(token string) (domain.SavedCompositeModule, bool) {
	if token == "" {
		return domain.SavedCompositeModule{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.savedComposites {
		if c.Token == token {
			return c, true
		}
	}
	return domain.SavedCompositeModule{}, false
}

func (s *Store) UpdateSavedCompositeComparePairs(token string, pairs []domain.CompositeComparePair) (domain.SavedCompositeModule, bool) {
	if token == "" {
		return domain.SavedCompositeModule{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.savedComposites {
		if s.savedComposites[i].Token == token {
			copied := make([]domain.CompositeComparePair, len(pairs))
			copy(copied, pairs)
			s.savedComposites[i].ComparePairs = copied
			s.savedComposites[i].UpdatedAtUTC = time.Now().UTC()
			_ = s.persistLocked()
			return s.savedComposites[i], true
		}
	}
	return domain.SavedCompositeModule{}, false
}

func (s *Store) DeleteSavedComposite(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.savedComposites {
		if s.savedComposites[i].ID == id {
			s.savedComposites = append(s.savedComposites[:i], s.savedComposites[i+1:]...)
			_ = s.persistLocked()
			return true
		}
	}
	return false
}

// Module Alert Thresholds CRUD
func (s *Store) UpsertAlertThreshold(rule domain.ModuleAlertThreshold) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.alertThresholds {
		if s.alertThresholds[i].ID == rule.ID {
			s.alertThresholds[i] = rule
			_ = s.persistLocked()
			return
		}
	}
	s.alertThresholds = append([]domain.ModuleAlertThreshold{rule}, s.alertThresholds...)
	if len(s.alertThresholds) > 500 {
		s.alertThresholds = s.alertThresholds[:500]
	}
	_ = s.persistLocked()
}

func (s *Store) ListAlertThresholds(moduleToken string) []domain.ModuleAlertThreshold {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ModuleAlertThreshold, 0, len(s.alertThresholds))
	for _, r := range s.alertThresholds {
		if moduleToken != "" && r.ModuleToken != moduleToken {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (s *Store) DeleteAlertThreshold(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.alertThresholds {
		if s.alertThresholds[i].ID == id {
			s.alertThresholds = append(s.alertThresholds[:i], s.alertThresholds[i+1:]...)
			_ = s.persistLocked()
			return true
		}
	}
	return false
}

func (s *Store) MarkThresholdTriggered(id string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.alertThresholds {
		if s.alertThresholds[i].ID == id {
			ts := at.UTC()
			s.alertThresholds[i].LastTriggeredUTC = &ts
			s.alertThresholds[i].TriggerCount++
			s.alertThresholds[i].UpdatedAtUTC = ts
			_ = s.persistLocked()
			return
		}
	}
}

// Per-API-Page Module Users CRUD
func (s *Store) UpsertModuleUser(u domain.ModuleUserAccount) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.moduleUsers {
		if s.moduleUsers[i].ID == u.ID {
			s.moduleUsers[i] = u
			_ = s.persistLocked()
			return
		}
	}
	s.moduleUsers = append([]domain.ModuleUserAccount{u}, s.moduleUsers...)
	if len(s.moduleUsers) > 1000 {
		s.moduleUsers = s.moduleUsers[:1000]
	}
	_ = s.persistLocked()
}

func (s *Store) GetModuleUserByID(id string) (domain.ModuleUserAccount, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.moduleUsers {
		if u.ID == id {
			return u, true
		}
	}
	return domain.ModuleUserAccount{}, false
}

func (s *Store) GetModuleUserByModuleAndEmail(moduleToken, email string) (domain.ModuleUserAccount, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.moduleUsers {
		if u.ModuleToken == moduleToken && u.Email == email {
			return u, true
		}
	}
	return domain.ModuleUserAccount{}, false
}

func (s *Store) GetModuleUserByActivationHash(hash string) (domain.ModuleUserAccount, bool) {
	if hash == "" {
		return domain.ModuleUserAccount{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.moduleUsers {
		if u.ActivationTokenHash == hash {
			return u, true
		}
	}
	return domain.ModuleUserAccount{}, false
}

func (s *Store) ListModuleUsers() []domain.ModuleUserAccount {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.ModuleUserAccount, len(s.moduleUsers))
	copy(out, s.moduleUsers)
	return out
}

func (s *Store) DeleteModuleUser(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.moduleUsers {
		if s.moduleUsers[i].ID == id {
			s.moduleUsers = append(s.moduleUsers[:i], s.moduleUsers[i+1:]...)
			_ = s.persistLocked()
			return true
		}
	}
	return false
}

// UpsertCompositeCompareRecords persists time-aligned Device vs Forecast comparison points idempotently.
func (s *Store) UpsertCompositeCompareRecords(records []domain.CompositeCompareRecord) {
	if len(records) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := make(map[string]int, len(s.compositeCompareHistory))
	for i, existing := range s.compositeCompareHistory {
		idx[existing.ID] = i
	}
	sameFloatPtr := func(a, b *float64) bool {
		if a == nil && b == nil {
			return true
		}
		if a == nil || b == nil {
			return false
		}
		return *a == *b
	}
	changed := false
	for _, rec := range records {
		if rec.ID == "" {
			continue
		}
		if pos, ok := idx[rec.ID]; ok {
			prev := s.compositeCompareHistory[pos]
			if prev.DeviceTimeUTC != rec.DeviceTimeUTC ||
				!sameFloatPtr(prev.ValueA, rec.ValueA) ||
				!sameFloatPtr(prev.ValueB, rec.ValueB) ||
				prev.AbsDiff != rec.AbsDiff ||
				prev.PctDiff != rec.PctDiff ||
				prev.Missing != rec.Missing {
				s.compositeCompareHistory[pos] = rec
				changed = true
			}
			continue
		}
		idx[rec.ID] = len(s.compositeCompareHistory)
		s.compositeCompareHistory = append(s.compositeCompareHistory, rec)
		changed = true
	}
	if !changed {
		return
	}
	sort.Slice(s.compositeCompareHistory, func(i, j int) bool {
		if s.compositeCompareHistory[i].ForecastTimeUTC != s.compositeCompareHistory[j].ForecastTimeUTC {
			return s.compositeCompareHistory[i].ForecastTimeUTC > s.compositeCompareHistory[j].ForecastTimeUTC
		}
		return s.compositeCompareHistory[i].DeviceTimeUTC > s.compositeCompareHistory[j].DeviceTimeUTC
	})
	if len(s.compositeCompareHistory) > 20000 {
		s.compositeCompareHistory = s.compositeCompareHistory[:20000]
	}
	_ = s.persistLocked()
}

// ListCompositeCompareRecords returns persisted comparison records ordered newest first.
func (s *Store) ListCompositeCompareRecords(moduleToken string) []domain.CompositeCompareRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.CompositeCompareRecord, 0, len(s.compositeCompareHistory))
	for _, rec := range s.compositeCompareHistory {
		if moduleToken != "" && rec.ModuleToken != moduleToken {
			continue
		}
		out = append(out, rec)
	}
	return out
}
