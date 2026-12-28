package repository

import (
	"sort"
	"strings"
	"time"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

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
	u.Email = strings.ToLower(strings.TrimSpace(u.Email))
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.moduleUsers {
		if s.moduleUsers[i].ID == u.ID || (s.moduleUsers[i].ModuleToken == u.ModuleToken && strings.EqualFold(s.moduleUsers[i].Email, u.Email)) {
			u.ID = s.moduleUsers[i].ID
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
	target := strings.ToLower(strings.TrimSpace(email))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.moduleUsers {
		if u.ModuleToken == moduleToken && strings.EqualFold(strings.TrimSpace(u.Email), target) {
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
