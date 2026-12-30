package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tanbaocorp/axisstream-erp/internal/api"
	"github.com/tanbaocorp/axisstream-erp/internal/bridgeclient"
	"github.com/tanbaocorp/axisstream-erp/internal/config"
	"github.com/tanbaocorp/axisstream-erp/internal/domain"
	"github.com/tanbaocorp/axisstream-erp/internal/logger"
	"github.com/tanbaocorp/axisstream-erp/internal/realtime"
	"github.com/tanbaocorp/axisstream-erp/internal/repository"
	"github.com/tanbaocorp/axisstream-erp/internal/security"
	"github.com/tanbaocorp/axisstream-erp/internal/service"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	logRing := logger.NewLogRingBuffer(500)
	log := logger.NewJSONLogger(io.MultiWriter(os.Stdout, logRing), cfg.LogLevel)
	log.Info("Starting AxisTech ISO ERP Platform", "config", cfg.String())

	store, err := repository.NewEncryptedStore(cfg.DataFilePath, cfg.EncryptionKey)
	if err != nil {
		log.Error("Failed to initialize repository store", "error", err.Error())
		os.Exit(1)
	}
	store.EnableAsyncPersist()
	authMgr := security.NewAuthManager(cfg.EncryptionKey)
	tokenCodec := security.NewResourceTokenCodec(cfg.EncryptionKey)
	accessTracker := service.NewAccessTracker()
	reportSvc := service.NewDailyReportService(service.EmailReportConfig{
		RecipientEmail: cfg.ReportRecipientEmail,
		ReportHourVN:   cfg.ReportHourVN,
		SMTPHost:       cfg.SMTPHost,
		SMTPPort:       cfg.SMTPPort,
		SMTPUsername:   cfg.SMTPUsername,
		SMTPPassword:   cfg.SMTPPassword,
		SMTPFrom:       cfg.SMTPFrom,
	}, accessTracker, tokenCodec, log)

	loadedTokenPolicy := false
	if cfg.DatabaseURL != "" {
		pgCtx, pgCancel := context.WithTimeout(context.Background(), 10*time.Second)
		pgMirror, pgErr := repository.NewPostgresMirror(pgCtx, cfg.DatabaseURL)
		pgCancel()
		if pgErr != nil {
			log.Warn("PostgreSQL connection unavailable at startup (falling back to encrypted file store)", "error", pgErr.Error())
		} else {
			defer pgMirror.Close()
			authMgr.SetUserHooks(pgMirror.FindUserByEmail, pgMirror.RecordUserLogin)
			attachCtx, attachCancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := store.AttachPostgres(attachCtx, pgMirror); err != nil {
				log.Warn("PostgreSQL initial sync failed", "error", err.Error())
			} else {
				log.Info("PostgreSQL 16 ISO store attached")
			}
			attachCancel()

			// Wire Phase 2 persistence hooks and hydrate persisted governance state gracefully.
			tokenCodec.SetPersistenceHooks(
				func(pol security.TokenPolicyState) error {
					c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					return pgMirror.SaveTokenPolicy(c, pol)
				},
				func(ev security.TokenRotationEvent) error {
					c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					return pgMirror.InsertTokenRotationHistory(c, ev)
				},
			)
			accessTracker.SetPersistenceHooks(
				func(dev domain.AccessDeviceRecord) error {
					c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					return pgMirror.UpsertAPIAccessDevice(c, dev)
				},
				func(rec domain.AccessLogRecord) error {
					c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					return pgMirror.InsertAPIAccessLog(c, rec)
				},
			)
			reportSvc.SetPersistenceHook(func(rep domain.EmailReportRecord) error {
				c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				return pgMirror.InsertEmailReportLog(c, rep)
			})

			p2Ctx, p2Cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if pol, polErr := pgMirror.LoadTokenPolicy(p2Ctx); polErr != nil {
				log.Warn("Phase 2 token policy load skipped (migration 006 may not be applied yet)", "error", polErr.Error())
			} else if pol != nil {
				hist, _ := pgMirror.ListTokenRotationHistory(p2Ctx, 50)
				tokenCodec.LoadState(*pol, hist)
				loadedTokenPolicy = true
			}
			if devs, devErr := pgMirror.ListAPIAccessDevices(p2Ctx, 200); devErr != nil {
				log.Warn("Phase 2 access devices load skipped", "error", devErr.Error())
			} else {
				logs, _ := pgMirror.ListAPIAccessLogs(p2Ctx, 500)
				accessTracker.LoadState(devs, logs)
			}
			if reps, repErr := pgMirror.ListEmailReportLogs(p2Ctx, 60); repErr != nil {
				log.Warn("Phase 2 email reports load skipped", "error", repErr.Error())
			} else {
				reportSvc.LoadReports(reps)
			}
			p2Cancel()
		}
	}

	if !loadedTokenPolicy && cfg.TokenDefaultTTLDays != 7 {
		tokenCodec.UpdatePolicy(cfg.TokenDefaultTTLDays, cfg.TokenDefaultTTLDays > 0, "env-config")
	}

	hub := realtime.NewHub(64)
	bridge := bridgeclient.New(cfg.BridgeBaseURL, cfg.BridgeAPIKey)
	svc := service.NewERPService(store, bridge, hub, log)
	svc.ConfigureSecurityPolicy(cfg.RateLimitRPM, cfg.RequireAPIKey)
	svc.SetHistoryCacheTTL(30 * time.Second)
	worker := service.NewSyncWorker(svc, bridge, time.Duration(cfg.SyncIntervalSec)*time.Second, log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go worker.Start(ctx)
	go reportSvc.StartScheduler(ctx)
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if rotated, _, ev := tokenCodec.CheckAndAutoRotate(time.Now().UTC()); rotated && ev != nil {
					store.AppendAudit(domain.AuditEntry{
						ID:           fmt.Sprintf("aud-%d", ev.RotatedAtUTC.UnixNano()),
						TimestampUTC: ev.RotatedAtUTC,
						Actor:        ev.Actor,
						Action:       "TOKEN_ROTATED_AUTO_TTL",
						ResourceType: "token_policy",
						ResourceID:   fmt.Sprintf("gen-%d", ev.Generation),
						Details:      ev.Reason,
					})
					log.Info("Resource token generation auto-rotated by TTL scheduler", "generation", ev.Generation)
				}
			}
		}
	}()

	handler := api.NewHandler(svc, store, hub, log)
	handler.SetTokenCodec(tokenCodec)
	handler.SetAuthManager(authMgr)
	handler.SetAccessTracker(accessTracker)
	handler.SetDailyReportService(reportSvc)
	handler.SetLogDiagnostics(logRing, cfg.BridgeBaseURL, cfg.BridgeAPIKey, cfg.SMTPHost != "" && cfg.SMTPUsername != "")
	router := api.NewRouterWithOptions(handler, log, api.RouterSecurityOptions{
		RateLimitRPM:  cfg.RateLimitRPM,
		RequireAPIKey: cfg.RequireAPIKey,
		APIKey:        cfg.ERPAPIKey,
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("ERP HTTP Server listening", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("HTTP server error", "error", err.Error())
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	store.Close()
	log.Info("ERP HTTP Server stopped cleanly")
}
