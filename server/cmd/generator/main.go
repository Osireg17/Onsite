package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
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
		os.Getenv("RAILWAY_BUCKET_ENDPOINT"),
		os.Getenv("RAILWAY_BUCKET_REGION"),
		os.Getenv("RAILWAY_BUCKET_NAME"),
		os.Getenv("RAILWAY_BUCKET_ACCESS_KEY_ID"),
		os.Getenv("RAILWAY_BUCKET_SECRET_ACCESS_KEY"),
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

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	r.Post("/generate", generateHandler(riverClient))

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

// generateHandler enqueues a GenerateJobArgs job. Returns 202 if enqueued,
// 409 if a "generate" job is already pending or running (see
// GenerateJobArgs.InsertOpts).
func generateHandler(riverClient *river.Client[pgx.Tx]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := riverClient.Insert(r.Context(), generator.GenerateJobArgs{}, nil)
		if err != nil {
			zap.L().Error("failed to enqueue generate job", zap.Error(err))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		if res.UniqueSkippedAsDuplicate {
			w.WriteHeader(http.StatusConflict)
			return
		}

		w.WriteHeader(http.StatusAccepted)
	}
}
