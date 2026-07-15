package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"platform/backend/db/migrations"
)

const migrationTimeout = 2 * time.Minute

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger, os.Args[1:]); err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, args []string) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	command := "up"
	if len(args) > 0 {
		command = args[0]
	}
	if command != "up" && command != "down" && command != "status" {
		return fmt.Errorf("unsupported migration command %q", command)
	}

	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, database, migrations.Files)
	if err != nil {
		return fmt.Errorf("create migration provider: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()

	switch command {
	case "up":
		results, migrationErr := provider.Up(ctx)
		logResults(logger, results)
		if migrationErr != nil {
			return fmt.Errorf("apply migrations: %w", migrationErr)
		}
	case "down":
		result, migrationErr := provider.Down(ctx)
		if result != nil {
			logResults(logger, []*goose.MigrationResult{result})
		}
		if migrationErr != nil {
			return fmt.Errorf("roll back migration: %w", migrationErr)
		}
	case "status":
		statuses, migrationErr := provider.Status(ctx)
		if migrationErr != nil {
			return fmt.Errorf("read migration status: %w", migrationErr)
		}
		for _, status := range statuses {
			logger.Info("migration status", "source", status.Source.Path, "state", status.State)
		}
	}

	return nil
}

func logResults(logger *slog.Logger, results []*goose.MigrationResult) {
	for _, result := range results {
		logger.Info("migration applied",
			"source", result.Source.Path,
			"duration_ms", result.Duration.Milliseconds(),
		)
	}
}
