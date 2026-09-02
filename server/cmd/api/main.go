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
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/config"
	"github.com/osiobomighie/onsite/server/internal/logging"
	authMiddleware "github.com/osiobomighie/onsite/server/internal/middleware"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
	"go.uber.org/zap"
)

func main() {
	config.LoadDotenv()

	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	clerkKey := os.Getenv("CLERK_SECRET_KEY")
	if clerkKey == "" {
		zap.L().Fatal("CLERK_SECRET_KEY is required")
	}
	clerk.SetKey(clerkKey)

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		zap.L().Fatal("DATABASE_URL is required")
	}

	pool, err := postgres.NewPool(context.Background(), dbURL)
	if err != nil {
		zap.L().Fatal("failed to connect to database", zap.Error(err))
	}
	defer pool.Close()

	storageClient, err := storage.NewClient(
		context.Background(),
		os.Getenv("BUCKET_ENDPOINT"),
		os.Getenv("BUCKET_REGION"),
		os.Getenv("BUCKET_NAME"),
		os.Getenv("BUCKET_ACCESS_KEY_ID"),
		os.Getenv("BUCKET_SECRET_ACCESS_KEY"),
	)
	if err != nil {
		zap.L().Fatal("failed to connect to storage", zap.Error(err))
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Group(func(r chi.Router) {
		r.Use(authMiddleware.RequireAuth)
		r.Get("/problems", listProblemsHandler(func(ctx context.Context, params problems.ListParams) ([]problems.Problem, int, error) {
			return problems.ListProblems(ctx, pool, params)
		}))
		r.Get("/problems/{id}", getProblemHandler(func(ctx context.Context, id uuid.UUID, language string) (*getProblemResponse, error) {
			variant, err := problems.GetProblemVariant(ctx, pool, id, language)
			if err != nil {
				return nil, err
			}
			files := make([]problems.ProblemFile, len(variant.Manifest))
			for i, m := range variant.Manifest {
				content, err := storageClient.GetObject(ctx, m.ObjectKey)
				if err != nil {
					return nil, err
				}
				files[i] = problems.ProblemFile{Path: m.Path, Role: m.Role, Content: string(content)}
			}
			p := variant.Problem
			return &getProblemResponse{
				ID:         p.ID,
				Domain:     p.Domain,
				Difficulty: p.Difficulty,
				TaskTypes:  p.TaskTypes,
				Language:   variant.Language,
				Files:      files,
			}, nil
		}))
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	srv := &http.Server{Addr: ":" + port, Handler: r}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("api server error", zap.Error(err))
		}
	}()

	zap.L().Info("api listening", zap.String("port", port))
	<-ctx.Done()

	zap.L().Info("shutting down api")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		zap.L().Error("api shutdown error", zap.Error(err))
	}
}
