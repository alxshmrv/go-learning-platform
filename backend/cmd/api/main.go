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
	"platform/backend/internal/coderunner"
	"platform/backend/internal/community"
	"platform/backend/internal/config"
	"platform/backend/internal/dbsql"
	"platform/backend/internal/githubsource"
	"platform/backend/internal/httpapi"
	"platform/backend/internal/identity"
	"platform/backend/internal/learning"
	"platform/backend/internal/postgres"
	"platform/backend/internal/practice"
	"platform/backend/internal/profile"
	"platform/backend/internal/progress"
	"platform/backend/internal/projectlib"
	"platform/backend/internal/ratelimit"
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

	objects, err := blobstore.NewS3(rootCtx, cfg.ObjectStore)
	if err != nil {
		return err
	}
	runner, err := coderunner.NewJudge0(coderunner.Config{
		BaseURL: cfg.Runner.URL, AuthToken: cfg.Runner.AuthToken,
		LanguageID: cfg.Runner.LanguageID, LanguageName: cfg.Runner.LanguageName,
		Timeout: cfg.Runner.Timeout, PollInterval: cfg.Runner.PollInterval,
	})
	if err != nil {
		return fmt.Errorf("configure Judge0 runner: %w", err)
	}
	if err := checkDependencies(rootCtx,
		dependencyCheck{name: "postgres", check: pool.Ping},
		dependencyCheck{name: "object_storage", check: objects.Ping},
		dependencyCheck{name: "code_runner", check: runner.Ping},
	); err != nil {
		return fmt.Errorf("connect dependencies: %w", err)
	}

	verifier, err := identity.NewOIDCVerifier(rootCtx, cfg.OIDC.IssuerURL, cfg.OIDC.Audience)
	if err != nil {
		return err
	}

	repository := postgres.NewProfileRepository(dbsql.New(pool))
	users := postgres.NewUserRepository(dbsql.New(pool))
	profiles := profile.NewService(repository, objects, func(ctx context.Context, err error) {
		logger.WarnContext(ctx, "avatar cleanup failed",
			"request_id", httpapi.RequestID(ctx),
			"cause", err,
		)
	})
	learningRepository := postgres.NewLearningRepository(pool)
	learningService := learning.NewService(learningRepository, objects, func(ctx context.Context, err error) {
		logger.WarnContext(ctx, "content asset cleanup failed",
			"request_id", httpapi.RequestID(ctx),
			"cause", err,
		)
	})
	practiceService := practice.NewService(runner, postgres.NewPracticeRepository(pool))
	progressService := progress.NewService(postgres.NewProgressRepository(pool), time.Now)
	communityService := community.NewService(postgres.NewCommunityRepository(pool))
	projectService := projectlib.NewService(
		postgres.NewProjectLibraryRepository(pool), objects, githubsource.New(nil), learning.RenderMarkdown,
		func(ctx context.Context, err error) {
			logger.WarnContext(ctx, "project snapshot cleanup failed",
				"request_id", httpapi.RequestID(ctx),
				"cause", err,
			)
		},
	)
	practiceLimiter, err := ratelimit.New(ratelimit.Config{
		User: ratelimit.Policy{
			Burst:          cfg.Runner.RateLimit.UserBurst,
			RefillInterval: cfg.Runner.RateLimit.UserRefillInterval,
		},
		IP: ratelimit.Policy{
			Burst:          cfg.Runner.RateLimit.IPBurst,
			RefillInterval: cfg.Runner.RateLimit.IPRefillInterval,
		},
		MaxEntries: cfg.Runner.RateLimit.MaxEntries,
	})
	if err != nil {
		return fmt.Errorf("configure practice rate limit: %w", err)
	}
	readiness := func(ctx context.Context) error {
		return checkDependencies(ctx,
			dependencyCheck{name: "postgres", check: pool.Ping},
			dependencyCheck{name: "object_storage", check: objects.Ping},
			dependencyCheck{name: "code_runner", check: runner.Ping},
		)
	}
	requestBaseCtx, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewHandler(logger, httpapi.Dependencies{
			Verifier: verifier, Users: users, Profiles: profiles, Learning: learningService, Practice: practiceService,
			Progress:            progressService,
			Community:           communityService,
			Projects:            projectService,
			PracticeRateLimiter: practiceLimiter, Readiness: readiness,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		BaseContext:       func(net.Listener) context.Context { return requestBaseCtx },
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", server.Addr, err)
	}

	return serveHTTP(rootCtx, logger, server, listener, cancelRequests, shutdownTimeout)
}

func serveHTTP(
	rootCtx context.Context,
	logger *slog.Logger,
	server *http.Server,
	listener net.Listener,
	cancelRequests context.CancelFunc,
	gracefulTimeout time.Duration,
) error {
	errCh := make(chan error, 1)
	go func() {
		logger.Info("api started", "address", listener.Addr().String())
		if serveErr := server.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- fmt.Errorf("serving http: %w", serveErr)
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		cancelRequests()
		return serveErr
	case <-rootCtx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), gracefulTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		cancelRequests()
		closeErr := server.Close()
		return errors.Join(
			fmt.Errorf("shutting down http server: %w", err),
			closeErr,
		)
	}
	cancelRequests()
	if serveErr, ok := <-errCh; ok && serveErr != nil {
		return serveErr
	}

	logger.Info("api stopped gracefully")
	return nil
}

type dependencyCheck struct {
	name  string
	check func(context.Context) error
}

func checkDependencies(parent context.Context, checks ...dependencyCheck) error {
	ctx, cancel := context.WithTimeout(parent, dependencyTimeout)
	defer cancel()

	results := make(chan error, len(checks))
	for _, dependency := range checks {
		dependency := dependency
		go func() {
			if err := dependency.check(ctx); err != nil {
				results <- fmt.Errorf("%s: %w", dependency.name, err)
				return
			}
			results <- nil
		}()
	}

	errs := make([]error, 0, len(checks))
	for range checks {
		select {
		case err := <-results:
			if err != nil {
				errs = append(errs, err)
			}
		case <-ctx.Done():
			return errors.Join(append(errs, ctx.Err())...)
		}
	}
	return errors.Join(errs...)
}
