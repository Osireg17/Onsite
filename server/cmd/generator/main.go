package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/osiobomighie/onsite/server/internal/config"
	"github.com/osiobomighie/onsite/server/internal/generator"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/storage"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/zendev-sh/goai/provider/openai"
	"go.uber.org/zap"
)

func main() {
	config.LoadDotenv()

	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	zap.L().Info("generator starting")

	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		zap.L().Fatal("failed to connect to database", zap.Error(err))
	}
	defer pool.Close()

	bucket, err := storage.NewClient(ctx,
		os.Getenv("BUCKET_ENDPOINT"),
		os.Getenv("BUCKET_REGION"),
		os.Getenv("BUCKET_NAME"),
		os.Getenv("BUCKET_ACCESS_KEY_ID"),
		os.Getenv("BUCKET_SECRET_ACCESS_KEY"),
	)
	if err != nil {
		zap.L().Fatal("failed to connect to bucket", zap.Error(err))
	}

	model := openai.Chat("gpt-5.6-terra")
	judge0Client := judge0.NewClient(os.Getenv("JUDGE0_BASE_URL"), os.Getenv("JUDGE0_API_KEY"))

	worker := generator.NewWorker(model, judge0Client, pool, bucket)

	workers := river.NewWorkers()
	river.AddWorker(workers, worker)

	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 1},
		},
		Workers: workers,
	})
	if err != nil {
		zap.L().Fatal("failed to create river client", zap.Error(err))
	}

	if err := riverClient.Start(ctx); err != nil {
		zap.L().Fatal("failed to start river client", zap.Error(err))
	}

	if err := generator.ReconcileNonTerminalRuns(ctx, pool, riverClient); err != nil {
		zap.L().Warn("failed to reconcile generation runs at startup", zap.Error(err))
	}

	r := generator.NewHTTPHandler(pool, riverClient)

	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}

	srv := &http.Server{Addr: ":" + port, Handler: r}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("generator server error", zap.Error(err))
		}
	}()

	zap.L().Info("generator listening", zap.String("port", port))
	<-sigCtx.Done()

	zap.L().Info("shutting down generator")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		zap.L().Error("generator http shutdown error", zap.Error(err))
	}

	riverCtx, riverCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer riverCancel()
	if err := riverClient.Stop(riverCtx); err != nil {
		zap.L().Warn("failed to stop river client cleanly", zap.Error(err))
	}
}
