package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"platform/backend/internal/blobstore"
	"platform/backend/internal/config"
	"platform/backend/internal/dbsql"
	"platform/backend/internal/httpapi"
	"platform/backend/internal/identity"
	"platform/backend/internal/postgres"
	"platform/backend/internal/profile"
)

const (
	shutdownTimeout   = 10 * time.Second
	dependencyTimeout = 3 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(rootCtx, logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(rootCtx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadAPI()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	pool, err := pgxpool.New(rootCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()
	if err := withTimeout(rootCtx, pool.Ping); err != nil {
		return fmt.Errorf("connect database: %w", err)
	}

	objects, err := blobstore.NewS3(rootCtx, cfg.ObjectStore)
	if err != nil {
		return err
	}
	if err := withTimeout(rootCtx, objects.Ping); err != nil {
		return fmt.Errorf("connect object storage: %w", err)
	}

	verifier, err := identity.NewOIDCVerifier(rootCtx, cfg.OIDC.IssuerURL, cfg.OIDC.Audience)
	if err != nil {
		return err
	}

	repository := postgres.NewProfileRepository(dbsql.New(pool))
	profiles := profile.NewService(repository, objects)
	readiness := func(ctx context.Context) error {
		return errors.Join(
			withTimeout(ctx, pool.Ping),
			withTimeout(ctx, objects.Ping),
		)
	}

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewHandler(logger, httpapi.Dependencies{
			Verifier: verifier, Profiles: profiles, Readiness: readiness,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		BaseContext:       func(net.Listener) context.Context { return rootCtx },
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api started", "address", cfg.HTTPAddr)
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- fmt.Errorf("serving http: %w", serveErr)
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		return serveErr
	case <-rootCtx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down http server: %w", err)
	}

	logger.Info("api stopped gracefully")
	return nil
}

func withTimeout(parent context.Context, check func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(parent, dependencyTimeout)
	defer cancel()
	return check(ctx)
}
