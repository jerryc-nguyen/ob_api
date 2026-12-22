package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

func main() {
	if _, err := os.Stat(".env"); err == nil {
		_ = godotenv.Load(".env")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	direction := rivermigrate.DirectionUp
	if len(os.Args) > 1 && os.Args[1] == "down" {
		direction = rivermigrate.DirectionDown
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		log.Fatalf("create river migrator: %v", err)
	}

	res, err := migrator.Migrate(ctx, direction, nil)
	if err != nil {
		log.Fatalf("river migrate %s: %v", direction, err)
	}

	fmt.Printf("river migrate %s complete (%d versions)\n", direction, len(res.Versions))
}
