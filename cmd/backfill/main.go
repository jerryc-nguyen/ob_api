package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"ob_v2/api/internal/backfill"
	"ob_v2/api/internal/platform/logger"
)

func main() {
	if _, err := os.Stat(".env"); err == nil {
		_ = godotenv.Load(".env")
	}

	dryRun := flag.Bool("dry-run", false, "Count source rows without writing to target DB")
	batchSize := flag.Int("batch-size", 1000, "Batch size for target inserts")
	flag.Parse()

	srcURL := os.Getenv("SOURCE_DATABASE_URL")
	dstURL := os.Getenv("TARGET_DATABASE_URL")
	if srcURL == "" || dstURL == "" {
		log.Fatal("SOURCE_DATABASE_URL and TARGET_DATABASE_URL are required")
	}

	ctx := context.Background()
	srcPool, err := pgxpool.New(ctx, srcURL)
	if err != nil {
		log.Fatalf("connect source db: %v", err)
	}
	defer srcPool.Close()

	dstPool, err := pgxpool.New(ctx, dstURL)
	if err != nil {
		log.Fatalf("connect target db: %v", err)
	}
	defer dstPool.Close()

	appLog := logger.New("development")
	runner := backfill.NewRunner(srcPool, dstPool, appLog, backfill.Options{
		DryRun:    *dryRun,
		BatchSize: *batchSize,
	})

	if err := runner.Run(ctx); err != nil {
		log.Fatalf("backfill failed: %v", err)
	}
}
