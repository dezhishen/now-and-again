package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/config"
	"github.com/dezhishen/now-and-again/backend/internal/handler"
	"github.com/dezhishen/now-and-again/backend/internal/middleware"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/service"
	"github.com/dezhishen/now-and-again/backend/internal/webui"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/scheduler"
	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate/builtin"
)

// App is the composition root: it owns the database, repositories, services,
// HTTP router and lifecycle wiring.
type App struct {
	cfg         *config.Config
	DB          *gorm.DB
	Router      *gin.Engine
	reminderSvc *service.NotificationReminderService
}

// New wires all application dependencies from configuration.
func New(cfg *config.Config) (*App, error) {
	db, err := repository.NewDB(cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	migrationReport, err := repository.RunMigrations(db, repository.MigrateOptions{
		DataDir: cfg.DataDir,
		DBPath:  cfg.Database.Path,
	})
	if err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	if migrationReport.BackupPath != "" {
		logger.Infof("database backup created before migration: %s", migrationReport.BackupPath)
	}
	if len(migrationReport.Applied) > 0 {
		logger.Infof("database migrated: v%d -> v%d (%d migrations applied)",
			migrationReport.FromVersion, migrationReport.ToVersion, len(migrationReport.Applied))
	} else {
		logger.Infof("database schema up to date (v%d)", migrationReport.ToVersion)
	}
	repository.RunAll(db)

	// Load family defaults (env NA_FAMILY_DEFAULTS_PATH overrides YAML path,
	// NA_FAMILY_DEFAULTS_INIT=false disables).
	defaultsPath := os.Getenv("NA_FAMILY_DEFAULTS_PATH")
	if defaultsPath == "" {
		defaultsPath = filepath.Join(cfg.DataDir, "family_defaults.yaml")
	}
	service.LoadFamilyDefaults(defaultsPath)

	// ── Repositories ────────────────────────────────────────────
	userRepo := repository.NewUserRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	apiKeyRepo := repository.NewApiKeyRepo(db)
	floorPlanRepo := repository.NewFloorPlanRepo(db)
	imageRepo := repository.NewImageRepo(db)
	settingsRepo := repository.NewSettingsRepo(db)
	taskRepo := repository.NewTaskRepo(db)
	webhookRepo := repository.NewWebhookRepo(db)
	notificationRepo := repository.NewNotificationRepo(db)
	hook.GetManager().SetLogStore(repository.NewHookLogRepo(db))
	icsRepo := repository.NewIcsRepo(db)
	taskTemplateRepo := repository.NewTaskTemplateRepo(db)

	// ── Services ────────────────────────────────────────────────
	userSvc := service.NewUserService(userRepo, settingsRepo, cfg.JWTSecret)
	notificationSvc := service.NewNotificationService(notificationRepo)
	familySvc := service.NewFamilyService(familyRepo, floorPlanRepo, userRepo, notificationSvc)
	apiKeySvc := service.NewApiKeyService(apiKeyRepo)
	imageSvc := service.NewImageService(imageRepo, cfg.UploadDir)
	floorPlanSvc := service.NewFloorPlanService(floorPlanRepo, familyRepo, userRepo, imageSvc, imageRepo)

	// Scheduler with DB log
	if err := scheduler.Init(); err != nil {
		return nil, fmt.Errorf("init scheduler engine: %w", err)
	}
	scheduler.SetLogger(func(taskID, status, message string) {
		_ = taskRepo.CreateLog(taskID, status, message)
	})
	taskSvc := service.NewTaskService(taskRepo, familyRepo, notificationSvc)
	todoSvc := service.NewTodoService(taskRepo, familyRepo, notificationSvc)
	logSvc := service.NewLogService(taskRepo)
	icsSvc := service.NewIcsService(icsRepo, taskRepo, apiKeyRepo, userRepo, familyRepo)
	calendarSvc := service.NewCalendarService(taskRepo, familyRepo)
	webhookSvc := service.NewWebhookService(webhookRepo, taskRepo, familyRepo)
	taskTemplateSvc := service.NewTaskTemplateService(taskTemplateRepo)
	reminderSvc := service.NewNotificationReminderService(taskRepo, notificationRepo, notificationSvc, userRepo)

	// Set data dir for builtin provider (admins can place custom .yaml in ${DATA_DIR}/templates/)
	builtin.SetDataDir(cfg.DataDir)

	// Sync all providers at startup so the DB is populated.
	// Can be skipped via NA_SYNC_TEMPLATES_ON_STARTUP=false for fast E2E startup.
	syncOnStartup := true
	if v := strings.ToLower(os.Getenv("NA_SYNC_TEMPLATES_ON_STARTUP")); v == "0" || v == "false" {
		syncOnStartup = false
	}
	if syncOnStartup {
		// Each provider logs its own errors; failures do not block startup.
		if err := taskTemplateSvc.SyncAll(context.Background()); err != nil {
			logger.Warnf("warning: initial task template sync failed: %v", err)
		}
	} else {
		logger.Infof("skip initial task template sync (NA_SYNC_TEMPLATES_ON_STARTUP=%s)", os.Getenv("NA_SYNC_TEMPLATES_ON_STARTUP"))
	}

	// ── Bundle contracts ────────────────────────────────────────
	allContracts := service.NewAllContracts(userSvc, familySvc, apiKeySvc, floorPlanSvc, taskSvc, todoSvc, logSvc, calendarSvc, webhookSvc, notificationSvc, taskTemplateSvc)

	// ── HTTP Router ─────────────────────────────────────────────
	router := gin.Default()
	router.Use(middleware.RequestTimezone())
	router.Use(middleware.CORS())
	router.Static("/uploads", cfg.UploadDir)

	auth := router.Group("")
	auth.Use(middleware.JWTAuth(cfg.JWTSecret, apiKeyRepo))
	auth.Use(middleware.ScopeGuard())

	// Family-scoped routes: X-Family-Id header required (falls back to default)
	familyAuth := router.Group("")
	familyAuth.Use(middleware.JWTAuth(cfg.JWTSecret, apiKeyRepo))
	familyAuth.Use(middleware.ScopeGuard())
	familyAuth.Use(middleware.FamilyGuard(familySvc))

	// Admin-only routes (JWT user must have admin role; API key must have admin scope)
	adminAuth := auth.Group("")
	adminAuth.Use(middleware.AdminGuard(userSvc))

	// Family-owner-only routes (JWT user must be family owner; API key must have family:admin scope)
	ownerAuth := familyAuth.Group("")
	ownerAuth.Use(middleware.OwnerGuard(familySvc))

	handler.RegisterRoutes(handler.RouteDeps{
		Router:       router,
		Auth:         auth,
		AdminAuth:    adminAuth,
		FamilyAuth:   familyAuth,
		OwnerAuth:    ownerAuth,
		Contracts:    allContracts,
		Image:        handler.NewImageHandlers(imageRepo),
		Settings:     handler.NewSettingsHandlers(settingsRepo),
		Task:         &handler.TaskHandlers{Svc: taskSvc},
		Todo:         &handler.TodoHandlers{Svc: todoSvc},
		Log:          &handler.LogHandlers{Svc: logSvc},
		Ics:          &handler.IcsHandlers{Svc: icsSvc},
		Calendar:     &handler.CalendarHandlers{Svc: calendarSvc},
		Location:     &handler.LocationHandlers{C: floorPlanSvc},
		Webhook:      &handler.WebhookHandlers{Svc: webhookSvc},
		Notification: &handler.NotificationHandlers{Svc: notificationSvc},
		TaskTemplate: &handler.TaskTemplateHandlers{Svc: taskTemplateSvc},
	})

	// ── Frontend SPA ───────────────────────────────────────────
	webui.Serve(router)

	return &App{cfg: cfg, DB: db, Router: router, reminderSvc: reminderSvc}, nil
}

// Run starts the scheduler and HTTP server, and blocks until ctx is cancelled
// or the server fails.
func (a *App) Run(ctx context.Context) error {
	scheduler.Start()
	defer scheduler.Stop()
	runCtx, stopBackground := context.WithCancel(ctx)
	defer stopBackground()
	if a.reminderSvc != nil {
		go a.reminderSvc.Run(runCtx, 5*time.Minute)
	}

	srv := &http.Server{
		Addr:    net.JoinHostPort(a.cfg.Host, a.cfg.Port),
		Handler: a.Router,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Infof("server listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Infof("shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errCh
	}
}
