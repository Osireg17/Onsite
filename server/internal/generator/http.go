package generator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/health"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"go.uber.org/zap"
)

// NewHTTPHandler exposes the generator's operational API. Authentication is
// intentionally deferred until Clerk owns the application's auth boundary.
func NewHTTPHandler(pool *pgxpool.Pool, riverClient *river.Client[pgx.Tx]) http.Handler {
	r := chi.NewRouter()
	r.Use(logging.CorrelateHTTP)
	r.Get("/live", health.LivenessHandler)
	r.Get("/health", health.LivenessHandler) // Compatibility alias; Railway must use /ready.
	r.Get("/ready", health.ReadinessHandler(health.PostgresCheck(pool), func(ctx context.Context) error {
		_, err := riverClient.QueueList(ctx, river.NewQueueListParams().First(1))
		return err
	}))
	r.Post("/generate", generateHandler(pool, riverClient))
	r.Get("/generate/{runID}", getRunHandler(pool, riverClient))
	return r
}

type enqueueResponse struct {
	ID        uuid.UUID `json:"id"`
	Status    RunStatus `json:"status"`
	StatusURL string    `json:"status_url"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func generateHandler(pool *pgxpool.Pool, riverClient *river.Client[pgx.Tx]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runID := uuid.New()
		correlationID, ok := logging.CorrelationUUID(r.Context())
		if !ok {
			// Keep this handler safe for direct internal use outside the router
			// while normal HTTP requests always use CorrelateHTTP's UUID.
			correlationID = uuid.New()
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not begin generation run")
			return
		}
		defer tx.Rollback(r.Context()) //nolint:errcheck // no-op after Commit

		inserted, err := riverClient.InsertTx(r.Context(), tx, GenerateJobArgs{RunID: runID, CorrelationID: correlationID}, nil)
		if err != nil {
			logging.FromContext(r.Context()).Error("failed to enqueue generate job", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "could not enqueue generation run")
			return
		}
		if inserted.UniqueSkippedAsDuplicate {
			writeDuplicateRun(w, r.Context(), pool, inserted)
			return
		}

		if err := CreateQueued(r.Context(), tx, runID, correlationID, inserted.Job.ID); err != nil {
			if errors.Is(err, ErrActiveRun) {
				writeDuplicateRun(w, r.Context(), pool, inserted)
				return
			}
			logging.FromContext(r.Context()).Error("failed to create generation run", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "could not create generation run")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			logging.FromContext(r.Context()).Error("failed to commit generation run", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "could not create generation run")
			return
		}

		statusURL := runStatusURL(runID)
		w.Header().Set("Location", statusURL)
		writeJSON(w, http.StatusAccepted, enqueueResponse{ID: runID, Status: RunStatusQueued, StatusURL: statusURL})
	}
}

func getRunHandler(pool *pgxpool.Pool, riverClient *river.Client[pgx.Tx]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runID, err := uuid.Parse(chi.URLParam(r, "runID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "run ID must be a UUID")
			return
		}

		run, err := GetRun(r.Context(), pool, runID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "generation run not found")
			return
		}
		if err != nil {
			logging.FromContext(r.Context()).Error("failed to load generation run", zap.Error(err), zap.String("run_id", runID.String()))
			writeError(w, http.StatusInternalServerError, "could not load generation run")
			return
		}

		if !run.Status.terminal() {
			run, err = ReconcileRun(r.Context(), pool, riverClient, run)
			if err != nil {
				logging.FromContext(r.Context()).Error("failed to reconcile generation run", zap.Error(err), zap.String("run_id", runID.String()))
				writeError(w, http.StatusInternalServerError, "could not reconcile generation run")
				return
			}
		}

		writeJSON(w, http.StatusOK, run)
	}
}

func writeDuplicateRun(w http.ResponseWriter, ctx context.Context, pool *pgxpool.Pool, inserted *rivertype.JobInsertResult) {
	active, err := GetActiveRun(ctx, pool)
	if err == nil {
		writeJSON(w, http.StatusConflict, enqueueResponse{ID: active.ID, Status: active.Status, StatusURL: runStatusURL(active.ID)})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		logging.FromContext(ctx).Error("failed to load active generation run", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "could not load active generation run")
		return
	}

	// A worker records its terminal result immediately before River marks its
	// job complete. During that tiny handoff window River can still reject a
	// duplicate although the run is already terminal. Returning the job's run
	// ID still gives the caller the result rather than an opaque conflict.
	if inserted.Job != nil {
		run, lookupErr := GetRunByRiverJobID(ctx, pool, inserted.Job.ID)
		if lookupErr == nil {
			writeJSON(w, http.StatusConflict, enqueueResponse{ID: run.ID, Status: run.Status, StatusURL: runStatusURL(run.ID)})
			return
		}
		if !errors.Is(lookupErr, pgx.ErrNoRows) {
			logging.FromContext(ctx).Error("failed to load finalizing generation run", zap.Error(lookupErr), zap.Int64("river_job_id", inserted.Job.ID))
			writeError(w, http.StatusInternalServerError, "could not load active generation run")
			return
		}
		writeError(w, http.StatusConflict, fmt.Sprintf("a generation job is finalizing (River job %d)", inserted.Job.ID))
		return
	}
	writeError(w, http.StatusConflict, "a generation job is finalizing")
}

func runStatusURL(runID uuid.UUID) string {
	return "/generate/" + runID.String()
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		logging.FromContext(context.Background()).Warn("failed to write JSON response", zap.Error(err))
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
