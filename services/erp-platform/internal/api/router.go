package api

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/tanbaocorp/axisstream-erp/internal/security"
)

//go:embed static
var staticFiles embed.FS

type bundledAsset struct {
	contentType string
	data        []byte
}

var (
	staticBuildVersion = computeStaticBuildVersion()
	localAssetURLRe    = regexp.MustCompile(`(href|src)="(\/(?:css|js)\/[^"?#]+)"`)
	htmlIncludeRe      = regexp.MustCompile(`<!--\s*@include\s+(static/partials/[a-zA-Z0-9._-]+\.html)\s*-->`)
	bundledAssets      = loadBundledAssets()
)

func loadBundledAssets() map[string]bundledAsset {
	specs := []struct {
		route       string
		dir         string
		glob        string
		contentType string
	}{
		{"/js/app.js", "static/js/app", ".js", "application/javascript; charset=utf-8"},
		{"/js/charts.js", "static/js/charts", ".js", "application/javascript; charset=utf-8"},
		{"/js/module-view.js", "static/js/module-view", ".js", "application/javascript; charset=utf-8"},
		{"/css/app.css", "static/css/app", ".css", "text/css; charset=utf-8"},
	}
	out := make(map[string]bundledAsset, len(specs))
	for _, sp := range specs {
		entries, err := fs.ReadDir(staticFiles, sp.dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), sp.glob) {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			continue
		}
		var buf bytes.Buffer
		for i, name := range names {
			raw, err := fs.ReadFile(staticFiles, sp.dir+"/"+name)
			if err != nil {
				continue
			}
			if i > 0 {
				buf.WriteByte('\n')
			}
			buf.Write(raw)
		}
		out[sp.route] = bundledAsset{contentType: sp.contentType, data: buf.Bytes()}
	}
	return out
}

func resolveHTMLIncludes(raw []byte) []byte {
	return htmlIncludeRe.ReplaceAllFunc(raw, func(match []byte) []byte {
		sub := htmlIncludeRe.FindSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		part, err := fs.ReadFile(staticFiles, string(sub[1]))
		if err != nil {
			return match
		}
		return part
	})
}

func computeStaticBuildVersion() string {
	var files []string
	_ = fs.WalkDir(staticFiles, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		files = append(files, p)
		return nil
	})
	sort.Strings(files)
	h := sha256.New()
	for _, p := range files {
		raw, err := fs.ReadFile(staticFiles, p)
		if err != nil {
			continue
		}
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(raw)
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func injectAssetVersion(raw []byte, version string) []byte {
	if version == "" {
		return raw
	}
	metaTag := []byte(`<head>` + "\n  " + `<meta name="app-build-version" content="` + version + `" />`)
	out := bytes.Replace(raw, []byte("<head>"), metaTag, 1)
	return localAssetURLRe.ReplaceAll(out, []byte(`${1}="${2}?v=`+version+`"`))
}

func serveVersionedHTML(filePath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := fs.ReadFile(staticFiles, filePath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("X-App-Version", staticBuildVersion)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(injectAssetVersion(resolveHTMLIncludes(raw), staticBuildVersion))
	}
}

// NewRouter builds the complete Go stdlib HTTP mux for the ERP API + embedded Dashboard UI.
func NewRouter(h *Handler, log *slog.Logger) http.Handler {
	return NewRouterWithOptions(h, log, RouterSecurityOptions{RateLimitRPM: 300})
}

func resolveModulePageResourceName(h *Handler, reqPath string) string {
	switch {
	case strings.HasPrefix(reqPath, "/tbsgagtech/v1/modules/devices/"):
		tok := strings.Trim(strings.TrimPrefix(reqPath, "/tbsgagtech/v1/modules/devices/"), "/")
		if h != nil && h.tokens != nil && h.store != nil {
			if pid, did, err := h.tokens.DecodeDeviceToken(tok); err == nil {
				for _, d := range h.store.GetDevices(pid) {
					if d.ID == did && d.Name != "" {
						return d.Name
					}
				}
			}
		}
		return tokenShortLabel(tok, reqPath)
	case strings.HasPrefix(reqPath, "/tbsgagtech/v1/modules/forecast/"):
		tok := strings.Trim(strings.TrimPrefix(reqPath, "/tbsgagtech/v1/modules/forecast/"), "/")
		if h != nil && h.tokens != nil && h.store != nil {
			if pid, _, _, err := h.tokens.DecodeForecastToken(tok); err == nil {
				if bundle := h.store.GetForecast(pid); bundle != nil && bundle.MetNorway.Location != nil && bundle.MetNorway.Location.Name != "" {
					return bundle.MetNorway.Location.Name
				}
				return pid + " Forecast"
			}
		}
		return tokenShortLabel(tok, reqPath)
	case strings.HasPrefix(reqPath, "/tbsgagtech/v1/modules/composite/"):
		tok := strings.Trim(strings.TrimPrefix(reqPath, "/tbsgagtech/v1/modules/composite/"), "/")
		if h != nil && h.tokens != nil {
			if claims, err := h.tokens.DecodeCompositeToken(tok); err == nil && strings.TrimSpace(claims.Title) != "" {
				return claims.Title
			}
		}
		return tokenShortLabel(tok, reqPath)
	default:
		return reqPath
	}
}

// NewRouterWithOptions builds the ERP HTTP mux with custom ISO 27001 middleware options.
func NewRouterWithOptions(h *Handler, log *slog.Logger, opts RouterSecurityOptions) http.Handler {
	if opts.SessionClaimsResolver == nil && h != nil && h.auth != nil {
		opts.SessionClaimsResolver = func(r *http.Request) (*security.SessionClaims, bool) {
			cookie, err := r.Cookie(security.SessionCookieName)
			if err != nil {
				return nil, false
			}
			return h.auth.VerifySession(cookie.Value)
		}
	}
	if opts.SessionVerifier == nil && opts.SessionClaimsResolver != nil {
		resolver := opts.SessionClaimsResolver
		opts.SessionVerifier = func(r *http.Request) bool {
			_, ok := resolver(r)
			return ok
		}
	}
	if opts.ModuleSessionVerifier == nil && h != nil && h.auth != nil {
		opts.ModuleSessionVerifier = func(r *http.Request) bool {
			cookie, err := r.Cookie(security.ModuleSessionCookieName)
			if err != nil {
				return false
			}
			_, ok := h.auth.VerifyModuleSession(cookie.Value)
			return ok
		}
	}

	metrics := newMetricsRegistry()
	opts.metrics = metrics
	if h != nil {
		h.metrics = metrics
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", h.HealthLive)
	mux.HandleFunc("GET /health/ready", h.HealthReady)
	mux.HandleFunc("GET /metrics", h.metricsHandler(metrics, opts.APIKey, opts.SessionClaimsResolver))
	mux.HandleFunc("GET /api/erp/v1/logs", h.GetSystemLogs(opts.APIKey))
	mux.HandleFunc("GET /api/erp/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("X-App-Version", staticBuildVersion)
		writeJSON(w, http.StatusOK, map[string]string{"version": staticBuildVersion})
	})

	mux.HandleFunc("GET /api/erp/v1/dashboard", h.GetDashboard)
	mux.HandleFunc("GET /api/erp/v1/security/status", h.GetSecurityStatus)
	mux.HandleFunc("GET /api/erp/v1/projects", h.ListProjects)
	mux.HandleFunc("GET /api/erp/v1/devices", h.ListDevices)
	mux.HandleFunc("GET /api/erp/v1/telemetry", h.GetTelemetry)
	mux.HandleFunc("GET /api/erp/v1/telemetry/history", h.GetTelemetryHistory)
	mux.HandleFunc("POST /api/erp/v1/telemetry/import-csv", h.PostImportTelemetryCSV)
	mux.HandleFunc("GET /api/erp/v1/fields", h.ListFields)
	mux.HandleFunc("GET /api/erp/v1/assets", h.ListAssets)
	mux.HandleFunc("GET /api/erp/v1/alerts/policies", h.ListAlertPolicies)
	mux.HandleFunc("GET /api/erp/v1/alerts/history", h.ListAlertHistory)
	mux.HandleFunc("GET /api/erp/v1/forecast", h.GetForecast)
	mux.HandleFunc("GET /api/erp/v1/incidents", h.ListIncidents)
	mux.HandleFunc("POST /api/erp/v1/incidents/", h.IncidentAction)
	mux.HandleFunc("GET /api/erp/v1/exchange/weather", h.GetWeatherExchange)
	mux.HandleFunc("GET /api/erp/v1/exchange/weather/export.csv", h.ExportWeatherCSV)
	mux.HandleFunc("GET /api/erp/v1/audit", h.ListAudit)
	mux.HandleFunc("POST /api/erp/v1/sync/now", h.TriggerSync)
	mux.HandleFunc("GET /api/erp/v1/events", h.StreamEvents)

	// Phase 2 Governance APIs (Token Rotation, Hybrid MAC/Fingerprint Access Tracking, Daily Reports)
	mux.HandleFunc("GET /api/erp/v1/tokens/policy", h.GetTokensPolicy)
	mux.HandleFunc("POST /api/erp/v1/tokens/policy", h.PostTokensPolicy)
	mux.HandleFunc("POST /api/erp/v1/tokens/rotate", h.PostTokensRotate)
	mux.HandleFunc("GET /api/erp/v1/access/summary", h.GetAccessSummary)
	mux.HandleFunc("GET /api/erp/v1/access/devices", h.GetAccessDevices)
	mux.HandleFunc("GET /api/erp/v1/access/logs", h.GetAccessLogs)
	mux.HandleFunc("GET /api/erp/v1/access/modules-audit", h.GetModulesAuditSummary)
	mux.HandleFunc("GET /api/erp/v1/modules/users", h.ListModuleUsersAdmin)
	mux.HandleFunc("POST /api/erp/v1/modules/users/", h.PostModuleUserStatusAdmin)
	mux.HandleFunc("DELETE /api/erp/v1/modules/users/", h.DeleteModuleUserAdmin)
	mux.HandleFunc("GET /api/erp/v1/reports/daily", h.GetDailyReports)
	mux.HandleFunc("POST /api/erp/v1/reports/send-now", h.PostDailyReportSendNow)

	// ISO Authentication API & Login Page
	mux.HandleFunc("POST /api/auth/login", h.PostAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", h.PostAuthLogout)
	mux.HandleFunc("GET /api/auth/me", h.GetAuthMe)
	serveLoginView := serveVersionedHTML("static/login.html")
	mux.HandleFunc("GET /login", serveLoginView)
	mux.HandleFunc("GET /tbsgagtech/v1/login", serveLoginView)

	// Portable ISO 27001 encrypted REST endpoints (tbsgagtech namespace)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/catalog", h.GetModulesCatalog)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/devices/", h.GetDeviceModule)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/forecast/", h.GetForecastModule)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/composite/saved", h.ListSavedComposites)
	mux.HandleFunc("DELETE /api/tbsgagtech/v1/modules/composite/saved/", h.DeleteSavedComposite)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/composite/compare/export.csv", h.ExportCompositeCompareCSV)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/composite/compare", h.GetCompositeCompare)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/composite/compare-pairs", h.SaveCompositeComparePairs)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/composite", h.CreateCompositeModule)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/composite/", h.GetCompositeModule)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/thresholds", h.ListModuleThresholds)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/thresholds", h.CreateModuleThreshold)
	mux.HandleFunc("DELETE /api/tbsgagtech/v1/modules/thresholds/", h.DeleteModuleThreshold)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/users/register", h.PostModuleUserRegister)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/auth/login", h.PostModuleAuthLogin)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/auth/logout", h.PostModuleAuthLogout)
	mux.HandleFunc("POST /api/tbsgagtech/v1/modules/auth/change-password", h.PostModuleAuthChangePassword)
	mux.HandleFunc("GET /api/tbsgagtech/v1/modules/auth/me", h.GetModuleAuthMe)
	mux.HandleFunc("GET /tbsgagtech/v1/activate", h.GetActivateModuleUser)

	// Dedicated Isolated Standalone Module Pages (strip all ERP chrome)
	serveModuleView := serveVersionedHTML("static/module-view.html")
	trackAndServeModuleView := func(w http.ResponseWriter, r *http.Request) {
		if h != nil && h.access != nil {
			gen := 1
			if h.tokens != nil {
				gen = h.tokens.GetPolicy().Generation
			}
			resName := resolveModulePageResourceName(h, r.URL.Path)
			h.access.RecordAccess(r.Context(), r, "API_PAGE", r.URL.Path, resName, gen, http.StatusOK)
		}
		serveModuleView(w, r)
	}
	mux.HandleFunc("GET /tbsgagtech/v1/modules/devices/", trackAndServeModuleView)
	mux.HandleFunc("GET /tbsgagtech/v1/modules/forecast/", trackAndServeModuleView)
	mux.HandleFunc("GET /tbsgagtech/v1/modules/composite/", trackAndServeModuleView)

	// Admin-only Ops Console & Unified Backend Log Viewer (/log, /tbsgagtech/v1/log)
	serveLogView := serveVersionedHTML("static/log.html")
	guardAdminLogPage := func(w http.ResponseWriter, r *http.Request) {
		var claims *security.SessionClaims
		if opts.SessionClaimsResolver != nil {
			if c, ok := opts.SessionClaimsResolver(r); ok {
				claims = c
			}
		} else if h != nil {
			if c, ok := h.resolveAdminSession(r); ok {
				claims = c
			}
		}
		if claims == nil || !strings.EqualFold(strings.TrimSpace(claims.Role), "ADMIN") {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		serveLogView(w, r)
	}
	mux.HandleFunc("GET /log", guardAdminLogPage)
	mux.HandleFunc("GET /tbsgagtech/v1/log", guardAdminLogPage)

	// Deep-link ISO SPA routes (/tbsgagtech/v1/* admin ERP workspace)
	serveIndexView := serveVersionedHTML("static/index.html")
	mux.HandleFunc("GET /tbsgagtech/", serveIndexView)

	sub, err := fs.Sub(staticFiles, "static")
	if err == nil {
		fileServer := http.FileServer(http.FS(sub))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/", "/index.html":
				serveIndexView(w, r)
				return
			case "/log.html":
				guardAdminLogPage(w, r)
				return
			case "/module-view.html":
				serveModuleView(w, r)
				return
			case "/login.html":
				serveLoginView(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, "/css/") || strings.HasPrefix(r.URL.Path, "/js/") {
				if r.URL.Query().Get("v") == staticBuildVersion {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache, must-revalidate")
				}
				if b, ok := bundledAssets[r.URL.Path]; ok {
					w.Header().Set("Content-Type", b.contentType)
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(b.data)
					return
				}
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	return SecurityAndCorrelationMiddleware(log, mux, opts)
}
