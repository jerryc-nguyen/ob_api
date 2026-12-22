package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ob_v2/api/internal/app"
	"ob_v2/api/internal/config"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	appLog := logger.New(cfg.AppEnv, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		appLog.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	workerClient, err := app.NewWorkerClient(pool)
	if err != nil {
		appLog.Error("init worker client", "error", err)
		os.Exit(1)
	}

	if err := workerClient.Start(ctx); err != nil {
		appLog.Error("start worker client", "error", err)
		os.Exit(1)
	}
	appLog.Info("starting worker", "env", cfg.AppEnv)

	<-ctx.Done()
	appLog.Info("shutting down worker")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := workerClient.Stop(shutdownCtx); err != nil {
		appLog.Error("worker shutdown", "error", err)
	}
}
