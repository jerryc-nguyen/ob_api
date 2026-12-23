package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"ob_v2/api/internal/backfill"
	"ob_v2/api/internal/platform/logger"
)

func main() {
	if _, err := os.Stat(".env"); err == nil {
		_ = godotenv.Load(".env")
	}

	list := flag.Bool("list", false, "List all registered backfill jobs")
	jobID := flag.String("job", "", "Backfill job ID to run (see --list)")
	dryRun := flag.Bool("dry-run", false, "Count source rows without writing to target DB")
	batchSize := flag.Int("batch-size", 1000, "Batch size for target inserts")
	flag.Parse()

	if *list {
		fmt.Println("Available backfill jobs:")
		for _, j := range backfill.ListJobs() {
			fmt.Printf("  %-26s [%s] (envs: %s, idempotent: %v)\n    %s\n",
				j.ID, j.Date, strings.Join(j.RequiredEnvs, ", "), j.Idempotent, j.Description)
		}
		return
	}

	if *jobID == "" {
		log.Fatal("missing --job flag (run with --list to see available jobs)")
	}

	job, ok := backfill.FindJob(*jobID)
	if !ok {
		log.Fatalf("unknown job %q (run with --list to see available jobs)", *jobID)
	}

	ctx := context.Background()
	var srcPool, dstPool *pgxpool.Pool
	var err error

	if len(job.RequiredEnvs) == 1 && job.RequiredEnvs[0] == "DATABASE_URL" {
		dbURL := os.Getenv("DATABASE_URL")
		if dbURL == "" {
			log.Fatal("DATABASE_URL is required")
		}
		dstPool, err = pgxpool.New(ctx, dbURL)
		if err != nil {
			log.Fatalf("connect db: %v", err)
		}
		defer dstPool.Close()
	} else {
		srcURL := os.Getenv("SOURCE_DATABASE_URL")
		dstURL := os.Getenv("TARGET_DATABASE_URL")
		if srcURL == "" || dstURL == "" {
			log.Fatal("SOURCE_DATABASE_URL and TARGET_DATABASE_URL are required")
		}
		srcPool, err = pgxpool.New(ctx, srcURL)
		if err != nil {
			log.Fatalf("connect source db: %v", err)
		}
		defer srcPool.Close()

		dstPool, err = pgxpool.New(ctx, dstURL)
		if err != nil {
			log.Fatalf("connect target db: %v", err)
		}
		defer dstPool.Close()
	}

	appLog := logger.New("development")
	if err := job.Run(ctx, srcPool, dstPool, appLog, backfill.Options{
		DryRun:    *dryRun,
		BatchSize: *batchSize,
	}); err != nil {
		log.Fatalf("backfill %s failed: %v", job.ID, err)
	}
}
