package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/app"
	"ob_v2/api/internal/config"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/logger"
	"ob_v2/api/pkg/devlog"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	appLog := logger.New(cfg.AppEnv, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		dl     *devlog.Logger
		tracer pgx.QueryTracer
	)
	if cfg.LogLevel == "debug" {
		var closeLog func() error
		dl, closeLog = devlog.New(devlog.Config{
			LogFilePath:    cfg.DevLog.LogFile,
			SlowQueryLimit: cfg.DevLog.SlowQueryLimit(),
			RedactKeys:     cfg.DevLog.RedactKeys,
			SkipPaths:      cfg.DevLog.SkipPaths,
			NoColor:        cfg.DevLog.NoColor,
		})
		defer func() { _ = closeLog() }()
		tracer = dl.PgxTracer()
	}

	pool, err := db.NewPoolWithTracer(ctx, cfg, tracer)
	if err != nil {
		appLog.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	router, closeChat, err := app.NewRouterWithChat(ctx, cfg, pool, appLog, dl)
	if err != nil {
		appLog.Error("init router", "error", err)
		os.Exit(1)
	}

	srv := app.NewHTTPServer(cfg.HTTPAddr, router)
	go func() {
		appLog.Info("starting api server", "addr", cfg.HTTPAddr, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			appLog.Error("api server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	appLog.Info("shutting down api server")
	closeChat()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		appLog.Error("api server shutdown", "error", err)
	}
}
