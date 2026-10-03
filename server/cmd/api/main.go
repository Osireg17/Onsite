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
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/cmd/api/handlers"
	"github.com/osiobomighie/onsite/server/internal/bugreports"
	"github.com/osiobomighie/onsite/server/internal/health"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

func main() {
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
		os.Getenv("AWS_ENDPOINT_URL"),
		os.Getenv("AWS_DEFAULT_REGION"),
		os.Getenv("AWS_S3_BUCKET_NAME"),
		os.Getenv("AWS_ACCESS_KEY_ID"),
		os.Getenv("AWS_SECRET_ACCESS_KEY"),
	)
	if err != nil {
		zap.L().Fatal("failed to connect to storage", zap.Error(err))
	}

	judge0APIKey := os.Getenv("JUDGE0_API_KEY")
	if judge0APIKey == "" {
		zap.L().Fatal("JUDGE0_API_KEY is required")
	}
	judge0BaseURL := os.Getenv("JUDGE0_BASE_URL")
	if judge0BaseURL == "" {
		zap.L().Fatal("JUDGE0_BASE_URL is required")
	}
	judge0Client := judge0.NewClient(judge0BaseURL, judge0APIKey)

	gradingLimits, err := gradingLimitsFromEnv(os.Getenv)
	if err != nil {
		zap.L().Fatal("invalid configuration", zap.Error(err))
	}

	r := chi.NewRouter()
	r.Use(logging.CorrelateHTTP)

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	r.Get("/live", health.LivenessHandler)
	r.Get("/health", health.LivenessHandler) // Compatibility alias; Railway must use /ready.
	r.Get("/ready", health.ReadinessHandler(health.PostgresCheck(pool)))

	api := handlers.NewAPI(r, os.Getenv("ENABLE_API_DOCS") == "true")
	handlers.Register(api, handlers.Deps{
		ListProblems: func(ctx context.Context, params problems.ListParams) ([]problems.Problem, int, error) {
			return problems.ListProblems(ctx, pool, params)
		},
		GetProblem: func(ctx context.Context, id uuid.UUID, language string) (*handlers.GetProblemResponse, error) {
			variant, err := problems.GetProblemVariant(ctx, pool, id, language)
			if err != nil {
				return nil, err
			}
			// source files are the reference solution — never send them to candidates.
			files := make([]problems.ProblemFile, 0, len(variant.Manifest))
			for _, m := range variant.Manifest {
				if m.Role == problems.RoleSource {
					continue
				}
				content, err := storageClient.GetObject(ctx, m.ObjectKey)
				if err != nil {
					return nil, err
				}
				files = append(files, problems.ProblemFile{Path: m.Path, Role: m.Role, Content: string(content)})
			}
			p := variant.Problem
			return &handlers.GetProblemResponse{
				ID:         p.ID,
				Domain:     p.Domain,
				Difficulty: p.Difficulty,
				TaskTypes:  p.TaskTypes,
				Title:      p.Title,
				Language:   variant.Language,
				Files:      files,
			}, nil
		},
		ListSubmissionHistory: func(ctx context.Context, userID string, problemID uuid.UUID, limit, offset int) ([]submissions.HistoryItem, int, error) {
			return submissions.ListHistory(ctx, pool, userID, problemID, limit, offset)
		},
		CreateSubmission: func(ctx context.Context, userID string, problemID uuid.UUID, files []submissions.CandidateFile) (*submissions.Submission, error) {
			return submissions.Submit(ctx, pool, storageClient, judge0Client, userID, problemID, files)
		},
		RunTests: func(ctx context.Context, problemID uuid.UUID, files []submissions.CandidateFile) (*submissions.GradeResult, error) {
			return submissions.Run(ctx, pool, storageClient, judge0Client, problemID, files)
		},
		ReportBug: func(ctx context.Context, userID string, in bugreports.Input) (uuid.UUID, error) {
			return bugreports.Create(ctx, pool, storageClient, userID, in)
		},
	}, gradingLimits)

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	zap.L().Info("grading limits",
		zap.Int("requests_per_minute", gradingLimits.RequestsPerWindow),
		zap.Int("max_in_flight", gradingLimits.MaxInFlight))

	srv := newServer(":"+port, r)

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

func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
		WriteTimeout:      75 * time.Second,
	}
}
