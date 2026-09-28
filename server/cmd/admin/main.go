package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/cmd/admin/handlers"
	"github.com/osiobomighie/onsite/server/internal/generator"
	"github.com/osiobomighie/onsite/server/internal/health"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

func main() {
	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		zap.L().Fatal("invalid configuration", zap.Error(err))
	}
	clerk.SetKey(cfg.clerkKey)

	pool, err := postgres.NewPool(context.Background(), cfg.databaseURL)
	if err != nil {
		zap.L().Fatal("failed to connect to database", zap.Error(err))
	}
	defer pool.Close()

	generatorClient := generator.NewClient(cfg.generatorURL, nil)

	r := chi.NewRouter()
	r.Use(logging.CorrelateHTTP)

	r.Get("/live", health.LivenessHandler)
	r.Get("/health", health.LivenessHandler) // Compatibility alias; Railway must use /ready.
	r.Get("/ready", health.ReadinessHandler(health.PostgresCheck(pool)))

	api := handlers.NewAPI(r, cfg.docsEnabled)
	handlers.Register(api, handlers.Deps{
		ListProblems: func(ctx context.Context, params problems.ListParams) ([]problems.Problem, int, error) {
			return problems.ListProblems(ctx, pool, params)
		},
		ListRuns: func(ctx context.Context, limit, offset int) ([]generator.Run, int, error) {
			return generator.ListRuns(ctx, pool, limit, offset)
		},
		StartRun: generatorClient.StartRun,
	}, cfg.admins)

	srv := newServer(":"+cfg.port, r)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("admin server error", zap.Error(err))
		}
	}()

	zap.L().Info("admin listening", zap.String("port", cfg.port), zap.Int("admins", len(cfg.admins)))
	<-ctx.Done()

	zap.L().Info("shutting down admin")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		zap.L().Error("admin shutdown error", zap.Error(err))
	}
}

func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
		// Must exceed the generator client's 10s timeout so a slow generator
		// surfaces as a handled error rather than a dropped connection.
		WriteTimeout: 30 * time.Second,
	}
}
