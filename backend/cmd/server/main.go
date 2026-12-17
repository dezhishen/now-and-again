package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	_ "time/tzdata" // embed IANA tzdata so task timezones work without OS tzdata

	"github.com/dezhishen/now-and-again/backend/internal/app"
	"github.com/dezhishen/now-and-again/backend/internal/config"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
)

func main() {
	// ── Logger (must be first — config.Load may fail and call Fatalf) ────
	logDir := filepath.Join(os.Getenv("NA_DATA_DIR"), "logs")
	if logDir == "logs" || logDir == "/logs" {
		logDir = filepath.Join("data", "logs") // default when NA_DATA_DIR is empty
	}
	if _, err := logger.Init(logDir); err != nil {
		fmt.Fprintf(os.Stderr, "failed to init logger: %v\n", err)
	}
	defer logger.Sync()

	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("failed to load config: %v", err)
	}

	application, err := app.New(cfg)
	if err != nil {
		logger.Fatalf("failed to initialize app: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := application.Run(ctx); err != nil {
		logger.Fatalf("server error: %v", err)
	}
}
