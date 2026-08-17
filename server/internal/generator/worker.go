// Package generator holds the river job/worker that runs the content
// generation pipeline. This is the async counterpart to what cmd/generator's
// main.go used to do inline: sample a seed, run the pipeline, save on pass.
package generator

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/agents"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

// GenerateJobArgs triggers one run of the generation pipeline: sample a
// fresh seed, generate, and save if it passes the QA harness gate. No
// payload — every run samples its own seed rather than accepting one.
type GenerateJobArgs struct{}

func (GenerateJobArgs) Kind() string { return "generate" }

// InsertOpts blocks a second "generate" job from being enqueued while one is
// already pending or running — each run is an expensive multi-LLM-call
// pipeline, so duplicate concurrent runs from repeated button presses are
// rejected rather than queued.
func (GenerateJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		// Each attempt is a real LLM spend, so cap retries well below river's
		// default (25) rather than let a persistently-failing seed burn cost
		// unattended.
		MaxAttempts: 3,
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

func (w *Worker) Work(ctx context.Context, job *river.Job[GenerateJobArgs]) error {
	seed := generation.Sample()

	zap.L().Info("sampled seed",
		zap.String("domain", string(seed.Domain)),
		zap.String("task_types", string(seed.TaskTypes)),
		zap.String("difficulty", string(seed.Difficulty)),
	)

	files, harnessResult, err := agents.GeneratePipeline(ctx, w.model, w.judge0, seed)
	if err != nil {
		return fmt.Errorf("generator: pipeline failed: %w", err)
	}

	if !harnessResult.Passed {
		zap.L().Warn("generated problem failed the QA harness gate", zap.Strings("reasons", harnessResult.Reasons))
		if dumpErr := dumpFiles(files); dumpErr != nil {
			zap.L().Warn("failed to dump rejected generation's files for inspection", zap.Error(dumpErr))
		}
		return nil
	}
	zap.L().Info("generated problem passed the QA harness gate")

	problemID, err := problems.SaveAccepted(ctx, w.pool, w.bucket, seed, files)
	if err != nil {
		return fmt.Errorf("generator: saving accepted problem: %w", err)
	}

	zap.L().Info("saved accepted problem", zap.String("problem_id", problemID.String()))
	return nil
}
