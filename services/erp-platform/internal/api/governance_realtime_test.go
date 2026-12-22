package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/domain"
)

func TestGUT101_ForecastHistoryMergeAndRealtimeCellMotion(t *testing.T) {
	_, store, router := newGovWaveTestEnv(t)
	pid := store.GetProjects()[0].ID

	t1 := time.Date(2026, 12, 22, 6, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	v1, v2Old, v2New, v3 := 28.0, 29.0, 31.5, 30.2

	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Steps: []domain.ForecastStep{
				{TimeUTC: t1, Temperature: &v1},
				{TimeUTC: t2, Temperature: &v2Old},
			},
		},
	})
	store.SaveForecast(pid, &domain.ProjectForecastBundle{
		ProjectID: pid,
		MetNorway: domain.WeatherForecastReport{
			Provider: "MET Norway",
			Status:   "CONNECTED",
			Steps: []domain.ForecastStep{
				{TimeUTC: t2, Temperature: &v2New},
				{TimeUTC: t3, Temperature: &v3},
			},
		},
	})

	got := store.GetForecast(pid)
	if got == nil || len(got.MetNorway.Steps) != 3 {
		t.Fatalf("expected 3 merged forecast steps (T1, T2 updated, T3), got %+v", got)
	}
	if !got.MetNorway.Steps[0].TimeUTC.Equal(t1) || !got.MetNorway.Steps[2].TimeUTC.Equal(t3) {
		t.Fatalf("expected chronological merged steps, got %+v", got.MetNorway.Steps)
	}
	if got.MetNorway.Steps[1].Temperature == nil || *got.MetNorway.Steps[1].Temperature != v2New {
		t.Fatalf("expected T2 temperature updated to %.1f, got %v", v2New, got.MetNorway.Steps[1].Temperature)
	}

	iconsRec := httptest.NewRecorder()
	router.ServeHTTP(iconsRec, httptest.NewRequest(http.MethodGet, "/js/icons.js", nil))
	iconsJS := iconsRec.Body.String()
	for _, tok := range []string{"ERPCellMotion", "cell-flash-up", "cell-flash-down", "cell-flash-neutral", "pill-pop", "requestAnimationFrame"} {
		if !strings.Contains(iconsJS, tok) {
			t.Fatalf("icons.js missing %q", tok)
		}
	}

	cssRec := httptest.NewRecorder()
	router.ServeHTTP(cssRec, httptest.NewRequest(http.MethodGet, "/css/app.css", nil))
	appCSS := cssRec.Body.String()
	for _, tok := range []string{"@keyframes cell-flash-up", "@keyframes cell-flash-down", "@keyframes pill-pop", "prefers-reduced-motion"} {
		if !strings.Contains(appCSS, tok) {
			t.Fatalf("app.css missing %q", tok)
		}
	}
}
