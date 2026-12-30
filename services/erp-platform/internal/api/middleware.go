package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

type ctxKey string

const (
	correlationIDKey ctxKey = "correlation_id"
	sessionClaimsKey ctxKey = "session_claims"
	apiKeyValidKey   ctxKey = "api_key_valid"
)

// RouterSecurityOptions configures rate limiting, optional write API key protection, and iframe embedding allowlist.
type RouterSecurityOptions struct {
	RateLimitRPM          int
	RequireAPIKey         bool
	APIKey                string
	SessionVerifier       func(*http.Request) bool
	SessionClaimsResolver func(*http.Request) (*security.SessionClaims, bool)
	ModuleSessionVerifier func(*http.Request) bool
	EmbedAllowedOrigins   string
	metrics               *metricsRegistry
}

func isEmbeddableModulePage(method, reqPath string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	return strings.HasPrefix(reqPath, "/tbsgagtech/v1/modules/devices/") ||
		strings.HasPrefix(reqPath, "/tbsgagtech/v1/modules/forecast/") ||
		strings.HasPrefix(reqPath, "/tbsgagtech/v1/modules/composite/")
}

func resolveFrameAncestors(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "*" {
		return "*"
	}
	parts := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	allowed := []string{"'self'"}
	seen := map[string]bool{"'self'": true}
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" || strings.ContainsAny(tok, ";\r\n\"") {
			continue
		}
		if tok == "*" {
			return "*"
		}
		if tok == "'none'" {
			return "'none'"
		}
		if !strings.HasPrefix(tok, "https://") && !strings.HasPrefix(tok, "http://") {
			continue
		}
		if !seen[tok] {
			seen[tok] = true
			allowed = append(allowed, tok)
		}
	}
	if len(allowed) == 1 {
		return "*"
	}
	return strings.Join(allowed, " ")
}

func GetCorrelationID(ctx context.Context) string {
	if v, ok := ctx.Value(correlationIDKey).(string); ok && v != "" {
		return v
	}
	return ""
}

// GetSessionClaims returns verified session claims attached to the request context, if any.
func GetSessionClaims(ctx context.Context) *security.SessionClaims {
	if v, ok := ctx.Value(sessionClaimsKey).(*security.SessionClaims); ok {
		return v
	}
	return nil
}

// IsAPIKeyValid reports whether the request passed constant-time X-API-Key verification in middleware.
func IsAPIKeyValid(ctx context.Context) bool {
	v, ok := ctx.Value(apiKeyValidKey).(bool)
	return ok && v
}

func generateID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func WriteProblemJSON(w http.ResponseWriter, status int, title, detail, cid string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":           "https://errors.axisstream-erp.local/" + title,
		"title":          title,
		"status":         status,
		"detail":         detail,
		"correlation_id": cid,
	})
}

type ipRateLimiter struct {
	mu      sync.Mutex
	maxRPM  int
	calls   uint64
	windows map[string][]time.Time
}

func newIPRateLimiter(maxRPM int) *ipRateLimiter {
	if maxRPM <= 0 {
		maxRPM = 300
	}
	return &ipRateLimiter{maxRPM: maxRPM, windows: make(map[string][]time.Time)}
}

func (l *ipRateLimiter) allow(ip string) bool {
	return l.allowWithLimit(ip, l.maxRPM)
}

func (l *ipRateLimiter) allowWithLimit(bucket string, maxRPM int) bool {
	if maxRPM <= 0 {
		maxRPM = l.maxRPM
	}
	now := time.Now()
	cutoff := now.Add(-1 * time.Minute)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.calls%128 == 0 || len(l.windows) > 512 {
		for k, list := range l.windows {
			kept := list[:0]
			for _, ts := range list {
				if ts.After(cutoff) {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(l.windows, k)
			} else {
				l.windows[k] = kept
			}
		}
	}
	list := l.windows[bucket]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxRPM {
		l.windows[bucket] = kept
		return false
	}
	l.windows[bucket] = append(kept, now)
	return true
}

func clientIP(r *http.Request) string {
	host := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil && h != "" {
		host = h
	}
	if parsed := net.ParseIP(host); parsed != nil && (parsed.IsLoopback() || parsed.IsPrivate()) {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" && net.ParseIP(xri) != nil {
			return xri
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if first != "" && net.ParseIP(first) != nil {
				return first
			}
		}
	}
	if host != "" {
		return host
	}
	return "127.0.0.1"
}

func shortSHA256(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])[:12]
}

func extractModuleToken(reqPath string) (string, bool) {
	for _, prefix := range []string{
		"/api/tbsgagtech/v1/modules/devices/",
		"/api/tbsgagtech/v1/modules/forecast/",
		"/api/tbsgagtech/v1/modules/composite/",
	} {
		if strings.HasPrefix(reqPath, prefix) {
			tok := strings.Trim(strings.TrimPrefix(reqPath, prefix), "/")
			if tok != "" && !strings.Contains(tok, "/") {
				return tok, true
			}
		}
	}
	return "", false
}

func rateLimitSubject(r *http.Request, claims *security.SessionClaims, apiKeyValid bool, baseRPM int) (string, int) {
	if baseRPM <= 0 {
		baseRPM = 300
	}
	if claims != nil && claims.Email != "" {
		limit := baseRPM
		switch strings.ToUpper(strings.TrimSpace(claims.Role)) {
		case "ADMIN":
			if limit < 600 {
				limit = 600
			}
		case "VIEWER":
			if limit > 120 {
				limit = 120
			}
		}
		return "user:" + strings.ToLower(claims.Email), limit
	}
	if apiKeyValid {
		return "key:" + shortSHA256(strings.TrimSpace(r.Header.Get("X-API-Key"))), baseRPM
	}
	if tok, ok := extractModuleToken(r.URL.Path); ok {
		return "tok:" + shortSHA256(tok), baseRPM
	}
	return "ip:" + clientIP(r), baseRPM
}

type idempotencyEntry struct {
	status      int
	contentType string
	body        []byte
	expiresAt   time.Time
}

type idempotencyCache struct {
	mu      sync.Mutex
	entries map[string]idempotencyEntry
	maxSize int
	ttl     time.Duration
}

func newIdempotencyCache(maxSize int, ttl time.Duration) *idempotencyCache {
	return &idempotencyCache{
		entries: make(map[string]idempotencyEntry),
		maxSize: maxSize,
		ttl:     ttl,
	}
}

func (c *idempotencyCache) get(key string) (idempotencyEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return idempotencyEntry{}, false
	}
	if time.Now().After(e.expiresAt) {
		delete(c.entries, key)
		return idempotencyEntry{}, false
	}
	return e, true
}

func (c *idempotencyCache) set(key string, e idempotencyEntry) {
	now := time.Now()
	e.expiresAt = now.Add(c.ttl)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, existing := range c.entries {
		if now.After(existing.expiresAt) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) >= c.maxSize {
		var oldestKey string
		var oldestTime time.Time
		for k, existing := range c.entries {
			if oldestKey == "" || existing.expiresAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = existing.expiresAt
			}
		}
		if oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.entries[key] = e
}

type responseCapture struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (rc *responseCapture) WriteHeader(code int) {
	rc.status = code
	rc.ResponseWriter.WriteHeader(code)
}

func (rc *responseCapture) Write(p []byte) (int, error) {
	if rc.status == 0 {
		rc.status = http.StatusOK
	}
	if rc.buf.Len()+len(p) <= 1<<20 {
		rc.buf.Write(p)
	}
	return rc.ResponseWriter.Write(p)
}

type metricsStatusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *metricsStatusWriter) WriteHeader(code int) {
	if sw.status == 0 {
		sw.status = code
	}
	sw.ResponseWriter.WriteHeader(code)
}

func (sw *metricsStatusWriter) Write(p []byte) (int, error) {
	if sw.status == 0 {
		sw.status = http.StatusOK
	}
	return sw.ResponseWriter.Write(p)
}

func (sw *metricsStatusWriter) Flush() {
	if fl, ok := sw.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (sw *metricsStatusWriter) Unwrap() http.ResponseWriter {
	return sw.ResponseWriter
}

// SecurityAndCorrelationMiddleware enforces ISO 27001 headers, sliding-window rate limiting, optional API-key/session AuthN/AuthZ/CSRF, idempotency replay, and panic recovery.
func SecurityAndCorrelationMiddleware(log *slog.Logger, next http.Handler, opts ...RouterSecurityOptions) http.Handler {
	var cfg RouterSecurityOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	limiter := newIPRateLimiter(cfg.RateLimitRPM)
	idemCache := newIdempotencyCache(256, 5*time.Minute)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &metricsStatusWriter{ResponseWriter: w}
		w = sw
		defer func() {
			cfg.metrics.observeHTTP(r.Method, sw.status, time.Since(start))
		}()

		cid := r.Header.Get("X-Correlation-ID")
		if cid == "" {
			cid = generateID()
		}
		ctx := context.WithValue(r.Context(), correlationIDKey, cid)
		r = r.WithContext(ctx)

		embedOrigins := cfg.EmbedAllowedOrigins
		if embedOrigins == "" {
			embedOrigins = os.Getenv("EMBED_ALLOWED_ORIGINS")
		}
		frameAncestors := resolveFrameAncestors(embedOrigins)

		w.Header().Set("X-Correlation-ID", cid)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		baseCSP := "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data: blob: https://mt0.google.com https://mt1.google.com https://mt2.google.com https://mt3.google.com https://*.googleapis.com https://*.gstatic.com; connect-src 'self'; font-src 'self' data:"
		if isEmbeddableModulePage(r.Method, r.URL.Path) {
			w.Header().Set("Content-Security-Policy", baseCSP+"; frame-ancestors "+frameAncestors)
		} else {
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Content-Security-Policy", baseCSP)
		}

		defer func() {
			if rec := recover(); rec != nil {
				log.Error("HTTP handler panic recovered", "correlation_id", cid, "panic", rec)
				WriteProblemJSON(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "Internal server error", cid)
			}
		}()

		if strings.HasPrefix(r.URL.Path, "/api/") {
			provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
			expected := strings.TrimSpace(cfg.APIKey)
			apiKeyValid := expected != "" && len(provided) == len(expected) && subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
			if apiKeyValid {
				r = r.WithContext(context.WithValue(r.Context(), apiKeyValidKey, true))
			}

			var claims *security.SessionClaims
			sessionValid := false
			if cfg.SessionClaimsResolver != nil {
				claims, sessionValid = cfg.SessionClaimsResolver(r)
				if sessionValid && claims != nil {
					r = r.WithContext(context.WithValue(r.Context(), sessionClaimsKey, claims))
				}
			}
			if !sessionValid && cfg.SessionVerifier != nil {
				sessionValid = cfg.SessionVerifier(r)
			}

			if r.Method == http.MethodPost && (r.URL.Path == "/api/auth/login" ||
				r.URL.Path == "/api/tbsgagtech/v1/modules/auth/login" ||
				r.URL.Path == "/api/tbsgagtech/v1/modules/auth/change-password" ||
				r.URL.Path == "/api/tbsgagtech/v1/modules/users/register") {
				if !limiter.allowWithLimit("login:"+clientIP(r), 15) {
					cfg.metrics.incRateLimitRejected()
					w.Header().Set("Retry-After", "60")
					WriteProblemJSON(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Login rate limit exceeded", cid)
					return
				}
			}

			subject, limit := rateLimitSubject(r, claims, apiKeyValid, limiter.maxRPM)
			if !limiter.allowWithLimit(subject, limit) {
				cfg.metrics.incRateLimitRejected()
				w.Header().Set("Retry-After", "60")
				WriteProblemJSON(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "API rate limit exceeded", cid)
				return
			}

			isModulePublicAuth := r.URL.Path == "/api/tbsgagtech/v1/modules/users/register" ||
				r.URL.Path == "/api/tbsgagtech/v1/modules/auth/login" ||
				r.URL.Path == "/api/tbsgagtech/v1/modules/auth/logout" ||
				r.URL.Path == "/api/tbsgagtech/v1/modules/auth/change-password"
			isAuthEndpoint := r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/logout" || r.URL.Path == "/api/auth/me" || isModulePublicAuth
			isThresholdPath := strings.HasPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/thresholds")
			isModScopedWrite := isThresholdPath || r.URL.Path == "/api/tbsgagtech/v1/modules/composite/compare-pairs"
			isERPMutation := (r.Method == http.MethodPost || r.Method == http.MethodDelete) &&
				(strings.HasPrefix(r.URL.Path, "/api/erp/v1/") ||
					r.URL.Path == "/api/tbsgagtech/v1/modules/composite" ||
					strings.HasPrefix(r.URL.Path, "/api/tbsgagtech/v1/modules/composite/saved") ||
					isModScopedWrite)
			isERPRead := r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/erp/v1/") && r.URL.Path != "/api/erp/v1/version"
			isCatalogRead := r.Method == http.MethodGet && (r.URL.Path == "/api/tbsgagtech/v1/modules/catalog" || r.URL.Path == "/api/tbsgagtech/v1/modules/composite/saved")
			isProtectedPost := (r.Method == http.MethodPost || r.Method == http.MethodDelete) && !isAuthEndpoint

			hasModSessionCookie := false
			if isModScopedWrite && cfg.ModuleSessionVerifier != nil {
				hasModSessionCookie = cfg.ModuleSessionVerifier(r)
			}

			if cfg.RequireAPIKey && (isERPMutation || isERPRead || isCatalogRead || isProtectedPost) {
				if !apiKeyValid && !sessionValid && !(isModScopedWrite && hasModSessionCookie) {
					WriteProblemJSON(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing or invalid X-API-Key header or session", cid)
					return
				}
				if isERPMutation && !apiKeyValid {
					if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
						if u, err := url.Parse(origin); err != nil || !strings.EqualFold(u.Host, r.Host) {
							WriteProblemJSON(w, http.StatusForbidden, "CSRF_ORIGIN_MISMATCH", "Cross-origin state mutation denied", cid)
							return
						}
					}
					if claims != nil && strings.EqualFold(claims.Role, "VIEWER") {
						WriteProblemJSON(w, http.StatusForbidden, "FORBIDDEN_ROLE", "VIEWER role is not permitted to perform mutations", cid)
						return
					}
				}
			}

			if isERPMutation {
				idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
				if idemKey != "" && len(idemKey) <= 128 {
					cacheKey := subject + "|" + idemKey
					if cached, ok := idemCache.get(cacheKey); ok {
						if cached.contentType != "" {
							w.Header().Set("Content-Type", cached.contentType)
						}
						w.Header().Set("X-Idempotent-Replay", "true")
						w.WriteHeader(cached.status)
						_, _ = w.Write(cached.body)
						return
					}
					rec := &responseCapture{ResponseWriter: w}
					next.ServeHTTP(rec, r)
					status := rec.status
					if status == 0 {
						status = http.StatusOK
					}
					if rec.buf.Len() <= 1<<20 {
						bodyCopy := make([]byte, rec.buf.Len())
						copy(bodyCopy, rec.buf.Bytes())
						idemCache.set(cacheKey, idempotencyEntry{
							status:      status,
							contentType: rec.Header().Get("Content-Type"),
							body:        bodyCopy,
						})
					}
					return
				}
			}
		}

		next.ServeHTTP(w, r)
	})
}
