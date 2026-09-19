// Package generator holds the river job/worker that runs the content
// generation pipeline. This is the async counterpart to what cmd/generator's
// main.go used to do inline: sample a seed, run the pipeline, save on pass.
package generator

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/agents"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

const (
	// RunTimeout covers the complete generation workload, including its LLM
	// stages and QA harness. Terminal failure persistence has its own bounded
	// context so an expired workload context cannot hide the diagnostic.
	RunTimeout = 20 * time.Minute

	// failurePersistenceTimeout is deliberately independent of the River job
	// context, which may already have expired when a failure is recorded.
	failurePersistenceTimeout = 10 * time.Second
)

// GenerateJobArgs triggers one run of the generation pipeline. RunID links
// the asynchronous River execution to its durable, application-visible run
// record.
type GenerateJobArgs struct {
	RunID         uuid.UUID `json:"run_id"`
	CorrelationID uuid.UUID `json:"correlation_id"`
}

func (GenerateJobArgs) Kind() string { return "generate" }

// InsertOpts blocks a second "generate" job from being enqueued while one is
// already pending or running — each run is an expensive multi-LLM-call
// pipeline, so duplicate concurrent runs from repeated button presses are
// rejected rather than queued.
func (GenerateJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		// A pipeline failure is made visible immediately. Operators can inspect
		// the terminal diagnostic and explicitly start a fresh run instead of
		// spending on hidden retries.
		MaxAttempts: 1,
		UniqueOpts: river.UniqueOpts{
			ByState: []rivertype.JobState{
				rivertype.JobStateAvailable,
				rivertype.JobStatePending,
				rivertype.JobStateScheduled,
				rivertype.JobStateRunning,
				rivertype.JobStateRetryable,
			},
		},
	}
}

// Worker runs the generation pipeline as a river job.
type Worker struct {
	river.WorkerDefaults[GenerateJobArgs]

	model  provider.LanguageModel
	judge0 *judge0.Client
	pool   *pgxpool.Pool
	bucket *storage.Client
}

// NewWorker builds a Worker with the dependencies the pipeline needs to run.
func NewWorker(model provider.LanguageModel, judge0Client *judge0.Client, pool *pgxpool.Pool, bucket *storage.Client) *Worker {
	return &Worker{
		model:  model,
		judge0: judge0Client,
		pool:   pool,
		bucket: bucket,
	}
}

// Timeout overrides River's client-level default for this expensive,
// multi-stage job.
func (*Worker) Timeout(*river.Job[GenerateJobArgs]) time.Duration { return RunTimeout }

func (w *Worker) Work(ctx context.Context, job *river.Job[GenerateJobArgs]) error {
	ctx, logger := workerLogContext(ctx, job.Args)
	seed := generation.Sample()
	if err := MarkRunning(ctx, w.pool, job.Args.RunID, seed); err != nil {
		return fmt.Errorf("generator: marking run running: %w", err)
	}

	logger.Info("sampled seed",
		zap.String("domain", string(seed.Domain)),
		zap.String("task_types", string(seed.TaskTypes)),
		zap.String("difficulty", string(seed.Difficulty)),
	)

	files, title, harnessResult, err := agents.GeneratePipeline(ctx, w.model, w.judge0, seed)
	if err != nil {
		return w.fail(ctx, job.Args.RunID, fmt.Errorf("generator: pipeline failed: %w", err))
	}

	if !harnessResult.Passed {
		fields := []zap.Field{
			zap.Strings("reasons", harnessResult.Reasons),
			zap.Any("categories", harnessResult.Categories),
		}
		if len(harnessResult.Diagnostics) > 0 {
			fields = append(fields, zap.Any("reference_diagnostics", harnessResult.Diagnostics))
		}
		logger.Warn("generated problem failed the QA harness gate", fields...)
		if err := MarkRejected(ctx, w.pool, job.Args.RunID, harnessResult); err != nil {
			return w.fail(ctx, job.Args.RunID, fmt.Errorf("generator: recording QA rejection: %w", err))
		}
		return nil
	}
	logger.Info("generated problem passed the QA harness gate")

	problemID, err := problems.SaveAccepted(ctx, w.pool, w.bucket, seed, title, files)
	if err != nil {
		return w.fail(ctx, job.Args.RunID, fmt.Errorf("generator: saving accepted problem: %w", err))
	}

	if err := MarkSucceeded(ctx, w.pool, job.Args.RunID, problemID); err != nil {
		return w.fail(ctx, job.Args.RunID, fmt.Errorf("generator: recording accepted problem: %w", err))
	}

	logger.Info("saved accepted problem", zap.String("problem_id", problemID.String()))
	return nil
}

// workerLogContext ensures every log emitted by the worker's own control flow
// carries both identifiers needed to isolate one generation run.
func workerLogContext(ctx context.Context, args GenerateJobArgs) (context.Context, *zap.Logger) {
	ctx = logging.WithCorrelationID(ctx, args.CorrelationID)
	logger := logging.FromContext(ctx).With(zap.String("run_id", args.RunID.String()))
	return logging.WithLogger(ctx, logger), logger
}

func (w *Worker) fail(ctx context.Context, runID uuid.UUID, cause error) error {
	persistenceCtx, cancel := failurePersistenceContext()
	defer cancel()

	if err := MarkFailed(persistenceCtx, w.pool, runID, cause.Error()); err != nil {
		return fmt.Errorf("%w; generator: recording failure: %v", cause, err)
	}
	return cause
}

func failurePersistenceContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), failurePersistenceTimeout)
}
