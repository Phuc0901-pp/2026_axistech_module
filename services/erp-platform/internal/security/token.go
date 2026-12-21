package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DeviceTokenPrefix    = "dev_"
	ForecastTokenPrefix  = "fcp_"
	CompositeTokenPrefix = "cmp_"
	MaxCompositeDevices  = 20
	MaxCompositeForecast = 10
)

// CompositeDeviceRef stores a compact project+device pair inside a `cmp_` token.
type CompositeDeviceRef struct {
	ProjectID string `json:"p"`
	DeviceID  string `json:"d"`
}

// CompositeForecastRef stores a compact project+WGS84 point inside a `cmp_` token.
type CompositeForecastRef struct {
	ProjectID string  `json:"p"`
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lon"`
}

// CompositeTokenClaims represents the decrypted contents of an aggregated `cmp_` token.
type CompositeTokenClaims struct {
	Title     string                 `json:"title,omitempty"`
	Devices   []CompositeDeviceRef   `json:"devices,omitempty"`
	Forecasts []CompositeForecastRef `json:"forecasts,omitempty"`
}

type resourceTokenPayload struct {
	Type       string                 `json:"t"`
	ProjectID  string                 `json:"p"`
	DeviceID   string                 `json:"d,omitempty"`
	Latitude   *float64               `json:"lat,omitempty"`
	Longitude  *float64               `json:"lon,omitempty"`
	Title      string                 `json:"ti,omitempty"`
	Devices    []CompositeDeviceRef   `json:"ds,omitempty"`
	Forecasts  []CompositeForecastRef `json:"fs,omitempty"`
	Version    int                    `json:"v"`
	Generation int                    `json:"g,omitempty"`
}

// TokenPolicyState represents the active opaque token generation and TTL auto-rotation policy.
type TokenPolicyState struct {
	Generation        int        `json:"generation"`
	RotationSalt      string     `json:"-"`
	TTLDays           int        `json:"ttl_days"`
	AutoRotateEnabled bool       `json:"auto_rotate_enabled"`
	RotatedAtUTC      time.Time  `json:"rotated_at_utc"`
	NextRotationUTC   *time.Time `json:"next_rotation_utc,omitempty"`
	UpdatedBy         string     `json:"updated_by"`
}

// TokenRotationEvent records each generation bump (BOOTSTRAP, MANUAL, or AUTO_TTL).
type TokenRotationEvent struct {
	ID           string    `json:"id"`
	Generation   int       `json:"generation"`
	TriggerType  string    `json:"trigger_type"`
	Actor        string    `json:"actor"`
	Reason       string    `json:"reason"`
	RotatedAtUTC time.Time `json:"rotated_at_utc"`
}

// ResourceTokenCodec issues and verifies deterministic AES-256-GCM URL-safe opaque tokens
// for AxisTech devices (`dev_...`) and forecast points (`fcp_...`), with generation-based rotation.
type ResourceTokenCodec struct {
	mu          sync.RWMutex
	masterSeed  string
	key         []byte
	policy      TokenPolicyState
	history     []TokenRotationEvent
	savePolicy  func(TokenPolicyState) error
	saveHistory func(TokenRotationEvent) error
}

// NewResourceTokenCodec derives a 256-bit AES key from passphrase (or a deterministic local dev seed).
func NewResourceTokenCodec(passphrase string) *ResourceTokenCodec {
	seed := strings.TrimSpace(passphrase)
	if seed == "" {
		seed = "tbsgagtech-local-dev-seed"
	}
	now := time.Now().UTC()
	next := now.Add(7 * 24 * time.Hour)
	c := &ResourceTokenCodec{
		masterSeed: "tbsgagtech-token-v1|" + seed,
		policy: TokenPolicyState{
			Generation:        1,
			RotationSalt:      "",
			TTLDays:           7,
			AutoRotateEnabled: true,
			RotatedAtUTC:      now,
			NextRotationUTC:   &next,
			UpdatedBy:         "system",
		},
		history: []TokenRotationEvent{
			{
				ID:           "rot-gen-1",
				Generation:   1,
				TriggerType:  "BOOTSTRAP",
				Actor:        "system",
				Reason:       "Initial AES-256-GCM token generation",
				RotatedAtUTC: now,
			},
		},
	}
	c.deriveKeyLocked()
	return c
}

func (c *ResourceTokenCodec) deriveKeyLocked() {
	if c.policy.Generation <= 1 && c.policy.RotationSalt == "" {
		sum := sha256.Sum256([]byte(c.masterSeed))
		c.key = sum[:]
		return
	}
	material := c.masterSeed + "|gen|" + strconv.Itoa(c.policy.Generation) + "|" + c.policy.RotationSalt
	sum := sha256.Sum256([]byte(material))
	c.key = sum[:]
}

func clonePolicy(p TokenPolicyState) TokenPolicyState {
	out := p
	if p.NextRotationUTC != nil {
		t := p.NextRotationUTC.UTC()
		out.NextRotationUTC = &t
	}
	return out
}

func computeNextRotation(from time.Time, ttlDays int, autoEnabled bool) *time.Time {
	if !autoEnabled || ttlDays <= 0 {
		return nil
	}
	base := from.UTC()
	if base.IsZero() {
		base = time.Now().UTC()
	}
	t := base.Add(time.Duration(ttlDays) * 24 * time.Hour)
	return &t
}

func randomRotationSalt() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%016x", time.Now().UTC().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// SetPersistenceHooks registers optional storage callbacks for policy and rotation history.
func (c *ResourceTokenCodec) SetPersistenceHooks(savePolicy func(TokenPolicyState) error, saveHistory func(TokenRotationEvent) error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.savePolicy = savePolicy
	c.saveHistory = saveHistory
}

// GetPolicy returns a copy of the active token rotation policy.
func (c *ResourceTokenCodec) GetPolicy() TokenPolicyState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return clonePolicy(c.policy)
}

// ListHistory returns token rotation events ordered newest first.
func (c *ResourceTokenCodec) ListHistory() []TokenRotationEvent {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]TokenRotationEvent, len(c.history))
	copy(out, c.history)
	return out
}

// LoadState hydrates persisted token policy and rotation history and re-derives the active AES key.
func (c *ResourceTokenCodec) LoadState(state TokenPolicyState, events []TokenRotationEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if state.Generation < 1 {
		state.Generation = 1
	}
	if state.TTLDays < 0 {
		state.TTLDays = 0
	}
	if state.TTLDays > 365 {
		state.TTLDays = 365
	}
	if state.RotatedAtUTC.IsZero() {
		state.RotatedAtUTC = time.Now().UTC()
	}
	if strings.TrimSpace(state.UpdatedBy) == "" {
		state.UpdatedBy = "system"
	}
	c.policy = clonePolicy(state)
	c.deriveKeyLocked()
	if len(events) > 0 {
		c.history = make([]TokenRotationEvent, len(events))
		copy(c.history, events)
	}
}

// UpdatePolicy updates TTL days and auto-rotation setting without rotating the active generation.
func (c *ResourceTokenCodec) UpdatePolicy(ttlDays int, autoEnabled bool, actor string) TokenPolicyState {
	c.mu.Lock()
	if ttlDays < 0 {
		ttlDays = 0
	}
	if ttlDays > 365 {
		ttlDays = 365
	}
	cleanActor := strings.TrimSpace(actor)
	if cleanActor == "" {
		cleanActor = "admin"
	}
	if c.policy.RotatedAtUTC.IsZero() {
		c.policy.RotatedAtUTC = time.Now().UTC()
	}
	c.policy.TTLDays = ttlDays
	c.policy.AutoRotateEnabled = autoEnabled
	c.policy.UpdatedBy = cleanActor
	c.policy.NextRotationUTC = computeNextRotation(c.policy.RotatedAtUTC, ttlDays, autoEnabled)
	policyCopy := clonePolicy(c.policy)
	saveFn := c.savePolicy
	c.mu.Unlock()

	if saveFn != nil {
		_ = saveFn(policyCopy)
	}
	return policyCopy
}

func (c *ResourceTokenCodec) rotateLocked(now time.Time, triggerType, actor, reason string) (TokenPolicyState, TokenRotationEvent) {
	cleanActor := strings.TrimSpace(actor)
	if cleanActor == "" {
		cleanActor = "system"
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "Token key rotation"
	}
	salt := randomRotationSalt()
	c.policy.Generation++
	c.policy.RotationSalt = salt
	c.policy.RotatedAtUTC = now.UTC()
	c.policy.NextRotationUTC = computeNextRotation(c.policy.RotatedAtUTC, c.policy.TTLDays, c.policy.AutoRotateEnabled)
	c.policy.UpdatedBy = cleanActor
	c.deriveKeyLocked()

	ev := TokenRotationEvent{
		ID:           fmt.Sprintf("rot-%d-%s", c.policy.Generation, salt[:6]),
		Generation:   c.policy.Generation,
		TriggerType:  triggerType,
		Actor:        cleanActor,
		Reason:       cleanReason,
		RotatedAtUTC: c.policy.RotatedAtUTC,
	}
	c.history = append([]TokenRotationEvent{ev}, c.history...)
	if len(c.history) > 100 {
		c.history = c.history[:100]
	}
	return clonePolicy(c.policy), ev
}

// RotateManual immediately increments the token generation, invalidating all previously issued tokens.
func (c *ResourceTokenCodec) RotateManual(actor, reason string) (TokenPolicyState, TokenRotationEvent) {
	if strings.TrimSpace(reason) == "" {
		reason = "Manual administrator token reset"
	}
	c.mu.Lock()
	pol, ev := c.rotateLocked(time.Now().UTC(), "MANUAL", actor, reason)
	savePol := c.savePolicy
	saveHist := c.saveHistory
	c.mu.Unlock()

	if savePol != nil {
		_ = savePol(pol)
	}
	if saveHist != nil {
		_ = saveHist(ev)
	}
	return pol, ev
}

// CheckAndAutoRotate checks if the current TTL window has elapsed and rotates if enabled.
func (c *ResourceTokenCodec) CheckAndAutoRotate(now time.Time) (bool, TokenPolicyState, *TokenRotationEvent) {
	nowUTC := now.UTC()
	c.mu.RLock()
	due := c.policy.AutoRotateEnabled && c.policy.TTLDays > 0 && c.policy.NextRotationUTC != nil && !nowUTC.Before(*c.policy.NextRotationUTC)
	polCopy := clonePolicy(c.policy)
	c.mu.RUnlock()
	if !due {
		return false, polCopy, nil
	}

	c.mu.Lock()
	if !c.policy.AutoRotateEnabled || c.policy.TTLDays <= 0 || c.policy.NextRotationUTC == nil || nowUTC.Before(*c.policy.NextRotationUTC) {
		polCopy = clonePolicy(c.policy)
		c.mu.Unlock()
		return false, polCopy, nil
	}
	reason := fmt.Sprintf("Automatic TTL rotation (%d days elapsed)", c.policy.TTLDays)
	pol, ev := c.rotateLocked(nowUTC, "AUTO_TTL", "system:ttl-scheduler", reason)
	savePol := c.savePolicy
	saveHist := c.saveHistory
	c.mu.Unlock()

	if savePol != nil {
		_ = savePol(pol)
	}
	if saveHist != nil {
		_ = saveHist(ev)
	}
	evCopy := ev
	return true, pol, &evCopy
}

func (c *ResourceTokenCodec) encryptPayload(p resourceTokenPayload) (string, error) {
	c.mu.RLock()
	key := make([]byte, len(c.key))
	copy(key, c.key)
	gen := c.policy.Generation
	salt := c.policy.RotationSalt
	c.mu.RUnlock()

	if gen > 1 || salt != "" {
		p.Generation = gen
	} else {
		p.Generation = 0
	}

	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("marshal token payload: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("init gcm: %w", err)
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	nonce := mac.Sum(nil)[:gcm.NonceSize()]
	sealed := gcm.Seal(nil, nonce, raw, []byte(p.Type))
	combined := append(nonce, sealed...)
	return base64.RawURLEncoding.EncodeToString(combined), nil
}

func (c *ResourceTokenCodec) decryptPayload(encoded, expectedType string) (*resourceTokenPayload, error) {
	c.mu.RLock()
	key := make([]byte, len(c.key))
	copy(key, c.key)
	activeGen := c.policy.Generation
	activeSalt := c.policy.RotationSalt
	c.mu.RUnlock()

	blob, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("malformed token encoding")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("init gcm: %w", err)
	}
	ns := gcm.NonceSize()
	if len(blob) <= ns {
		return nil, errors.New("truncated resource token")
	}
	plain, err := gcm.Open(nil, blob[:ns], blob[ns:], []byte(expectedType))
	if err != nil {
		if activeGen > 1 || activeSalt != "" {
			return nil, errors.New("resource token expired or rotated")
		}
		return nil, errors.New("resource token authentication failed")
	}
	var p resourceTokenPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		return nil, errors.New("corrupted resource token payload")
	}
	if p.Type != expectedType || strings.TrimSpace(p.ProjectID) == "" {
		return nil, errors.New("invalid resource token claim")
	}
	tokGen := p.Generation
	if tokGen == 0 {
		tokGen = 1
	}
	if tokGen != activeGen {
		return nil, errors.New("resource token expired or rotated")
	}
	return &p, nil
}

// EncodeDeviceToken seals a project+device pair into an opaque `dev_<base64url>` token.
func (c *ResourceTokenCodec) EncodeDeviceToken(projectID, deviceID string) (string, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(deviceID) == "" {
		return "", errors.New("project_id and device_id are required")
	}
	tok, err := c.encryptPayload(resourceTokenPayload{
		Type:      "dev",
		ProjectID: projectID,
		DeviceID:  deviceID,
		Version:   1,
	})
	if err != nil {
		return "", err
	}
	return DeviceTokenPrefix + tok, nil
}

// DecodeDeviceToken authenticates and unwraps a `dev_<base64url>` token.
func (c *ResourceTokenCodec) DecodeDeviceToken(token string) (string, string, error) {
	if !strings.HasPrefix(token, DeviceTokenPrefix) {
		return "", "", errors.New("device token must start with dev_")
	}
	p, err := c.decryptPayload(strings.TrimPrefix(token, DeviceTokenPrefix), "dev")
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(p.DeviceID) == "" {
		return "", "", errors.New("missing device claim in token")
	}
	return p.ProjectID, p.DeviceID, nil
}

// EncodeForecastToken seals a project+WGS84 point into an opaque `fcp_<base64url>` token.
func (c *ResourceTokenCodec) EncodeForecastToken(projectID string, lat, lon float64) (string, error) {
	if strings.TrimSpace(projectID) == "" {
		return "", errors.New("project_id is required")
	}
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 || math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return "", errors.New("WGS84 latitude/longitude out of bounds")
	}
	rlat := math.Round(lat*1e5) / 1e5
	rlon := math.Round(lon*1e5) / 1e5
	tok, err := c.encryptPayload(resourceTokenPayload{
		Type:      "fcp",
		ProjectID: projectID,
		Latitude:  &rlat,
		Longitude: &rlon,
		Version:   1,
	})
	if err != nil {
		return "", err
	}
	return ForecastTokenPrefix + tok, nil
}

// DecodeForecastToken authenticates and unwraps an `fcp_<base64url>` token.
func (c *ResourceTokenCodec) DecodeForecastToken(token string) (string, float64, float64, error) {
	if !strings.HasPrefix(token, ForecastTokenPrefix) {
		return "", 0, 0, errors.New("forecast token must start with fcp_")
	}
	p, err := c.decryptPayload(strings.TrimPrefix(token, ForecastTokenPrefix), "fcp")
	if err != nil {
		return "", 0, 0, err
	}
	if p.Latitude == nil || p.Longitude == nil || *p.Latitude < -90 || *p.Latitude > 90 || *p.Longitude < -180 || *p.Longitude > 180 {
		return "", 0, 0, errors.New("invalid WGS84 coordinate claim")
	}
	return p.ProjectID, *p.Latitude, *p.Longitude, nil
}

// EncodeCompositeToken seals n devices + n forecast points into an opaque `cmp_<base64url>` token.
func (c *ResourceTokenCodec) EncodeCompositeToken(claims CompositeTokenClaims) (string, error) {
	devs := make([]CompositeDeviceRef, 0, len(claims.Devices))
	seenDev := make(map[string]bool)
	for _, d := range claims.Devices {
		pid := strings.TrimSpace(d.ProjectID)
		did := strings.TrimSpace(d.DeviceID)
		if pid == "" || did == "" {
			continue
		}
		key := pid + "|" + did
		if seenDev[key] {
			continue
		}
		seenDev[key] = true
		devs = append(devs, CompositeDeviceRef{ProjectID: pid, DeviceID: did})
	}
	fcs := make([]CompositeForecastRef, 0, len(claims.Forecasts))
	seenFc := make(map[string]bool)
	for _, f := range claims.Forecasts {
		pid := strings.TrimSpace(f.ProjectID)
		if pid == "" {
			continue
		}
		if math.IsNaN(f.Latitude) || math.IsInf(f.Latitude, 0) || f.Latitude < -90 || f.Latitude > 90 ||
			math.IsNaN(f.Longitude) || math.IsInf(f.Longitude, 0) || f.Longitude < -180 || f.Longitude > 180 {
			return "", errors.New("forecast WGS84 coordinate out of bounds")
		}
		rlat := math.Round(f.Latitude*1e5) / 1e5
		rlon := math.Round(f.Longitude*1e5) / 1e5
		key := fmt.Sprintf("%s|%.5f|%.5f", pid, rlat, rlon)
		if seenFc[key] {
			continue
		}
		seenFc[key] = true
		fcs = append(fcs, CompositeForecastRef{ProjectID: pid, Latitude: rlat, Longitude: rlon})
	}
	if len(devs) == 0 && len(fcs) == 0 {
		return "", errors.New("at least one device or forecast item is required")
	}
	if len(devs) > MaxCompositeDevices {
		return "", fmt.Errorf("maximum %d devices allowed in a composite module", MaxCompositeDevices)
	}
	if len(fcs) > MaxCompositeForecast {
		return "", fmt.Errorf("maximum %d forecasts allowed in a composite module", MaxCompositeForecast)
	}
	title := strings.TrimSpace(claims.Title)
	runes := []rune(title)
	if len(runes) > 80 {
		title = string(runes[:80])
	}
	primaryProj := "composite"
	if len(devs) > 0 {
		primaryProj = devs[0].ProjectID
	} else if len(fcs) > 0 {
		primaryProj = fcs[0].ProjectID
	}
	tok, err := c.encryptPayload(resourceTokenPayload{
		Type:      "cmp",
		ProjectID: primaryProj,
		Title:     title,
		Devices:   devs,
		Forecasts: fcs,
		Version:   1,
	})
	if err != nil {
		return "", err
	}
	return CompositeTokenPrefix + tok, nil
}

// DecodeCompositeToken authenticates and unwraps a `cmp_<base64url>` token.
func (c *ResourceTokenCodec) DecodeCompositeToken(token string) (*CompositeTokenClaims, error) {
	if !strings.HasPrefix(token, CompositeTokenPrefix) {
		return nil, errors.New("composite token must start with cmp_")
	}
	p, err := c.decryptPayload(strings.TrimPrefix(token, CompositeTokenPrefix), "cmp")
	if err != nil {
		return nil, err
	}
	if len(p.Devices) == 0 && len(p.Forecasts) == 0 {
		return nil, errors.New("composite token contains no modules")
	}
	return &CompositeTokenClaims{
		Title:     p.Title,
		Devices:   p.Devices,
		Forecasts: p.Forecasts,
	}, nil
}
