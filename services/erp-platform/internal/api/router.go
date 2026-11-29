package api

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

//go:embed static
var staticFiles embed.FS

var (
	staticBuildVersion = computeStaticBuildVersion()
	localAssetURLRe    = regexp.MustCompile(`(href|src)="(\/(?:css|js)\/[^"?#]+)"`)
)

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
		_, _ = w.Write(injectAssetVersion(raw, staticBuildVersion))
	}
}

// NewRouter builds the complete Go stdlib HTTP mux for the ERP API + embedded Dashboard UI.
func NewRouter(h *Handler, log *slog.Logger) http.Handler {
	return NewRouterWithOptions(h, log, RouterSecurityOptions{RateLimitRPM: 300})
}

// NewRouterWithOptions builds the ERP HTTP mux with custom ISO 27001 middleware options.
func NewRouterWithOptions(h *Handler, log *slog.Logger, opts RouterSecurityOptions) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", h.HealthLive)
	mux.HandleFunc("GET /health/ready", h.HealthReady)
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

	// Dedicated Isolated Standalone Module Pages (strip all ERP chrome)
	serveModuleView := serveVersionedHTML("static/module-view.html")
	mux.HandleFunc("GET /tbsgagtech/v1/modules/devices/", serveModuleView)
	mux.HandleFunc("GET /tbsgagtech/v1/modules/forecast/", serveModuleView)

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
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	return SecurityAndCorrelationMiddleware(log, mux, opts)
}
