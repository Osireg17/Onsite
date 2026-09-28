package generator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/qa"
	"github.com/riverqueue/river/rivertype"
)

// RunStatus is the application-visible lifecycle of a generation request.
// It intentionally distinguishes a QA rejection from an infrastructure or
// pipeline error: rejected runs completed normally, but did not produce a
// problem suitable for the corpus.
type RunStatus string

const (
	RunStatusQueued    RunStatus = "queued"
	RunStatusRunning   RunStatus = "running"
	RunStatusSucceeded RunStatus = "succeeded"
	RunStatusRejected  RunStatus = "rejected"
	RunStatusFailed    RunStatus = "failed"
)

// Run is the durable, operator-facing record for one generation request.
// RiverJobID is used only for reconciliation and is deliberately not exposed
// in the HTTP response.
type Run struct {
	ID            uuid.UUID     `json:"id"`
	CorrelationID uuid.UUID     `json:"correlation_id"`
	Status        RunStatus     `json:"status"`
	Seed          *Seed         `json:"seed,omitempty"`
	QAReasons     []string      `json:"qa_reasons,omitempty"`
	QACategories  []qa.Category `json:"qa_categories,omitempty"`
	Failure       *string       `json:"failure,omitempty"`
	ProblemID     *uuid.UUID    `json:"problem_id,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	StartedAt     *time.Time    `json:"started_at,omitempty"`
	FinishedAt    *time.Time    `json:"finished_at,omitempty"`

	RiverJobID int64 `json:"-"`
}

// Seed is the public representation of the parameters sampled for a run.
type Seed struct {
	Domain     generation.Domain     `json:"domain"`
	TaskTypes  generation.TaskTypes  `json:"task_types"`
	Difficulty generation.Difficulty `json:"difficulty"`
}

func (s RunStatus) terminal() bool {
	return s == RunStatusSucceeded || s == RunStatusRejected || s == RunStatusFailed
}

// ErrActiveRun indicates that a second run was requested while another run is
// queued or executing.
var ErrActiveRun = errors.New("a generation run is already active")

// CreateQueued inserts the application record in the same transaction that
// inserts the River job. A partial unique index serializes active runs even
// when trigger requests arrive concurrently.
func CreateQueued(ctx context.Context, tx pgx.Tx, runID, correlationID uuid.UUID, riverJobID int64) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO generation_runs (id, correlation_id, river_job_id, status) VALUES ($1, $2, $3, $4)`,
		runID, correlationID, riverJobID, RunStatusQueued,
	)
	if isUniqueViolation(err) {
		return ErrActiveRun
	}
	if err != nil {
		return fmt.Errorf("generator: creating run: %w", err)
	}
	return nil
}

// GetRun retrieves a single durable run record.
func GetRun(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID) (Run, error) {
	row := pool.QueryRow(ctx, `
		SELECT id, correlation_id, river_job_id, status, domain, task_types, difficulty,
		       qa_reasons, qa_categories, failure, problem_id,
		       created_at, started_at, finished_at
		FROM generation_runs
		WHERE id = $1`, runID)
	return scanRun(row)
}

// GetActiveRun returns the currently queued or running run, if one exists.
func GetActiveRun(ctx context.Context, pool *pgxpool.Pool) (Run, error) {
	row := pool.QueryRow(ctx, `
		SELECT id, correlation_id, river_job_id, status, domain, task_types, difficulty,
		       qa_reasons, qa_categories, failure, problem_id,
		       created_at, started_at, finished_at
		FROM generation_runs
		WHERE status IN ($1, $2)
		ORDER BY created_at ASC
		LIMIT 1`, RunStatusQueued, RunStatusRunning)
	return scanRun(row)
}

// GetRunByRiverJobID finds the application record linked to a River job. It
// covers the brief interval where the worker has written a terminal status but
// River has not yet transitioned the job out of running.
func GetRunByRiverJobID(ctx context.Context, pool *pgxpool.Pool, riverJobID int64) (Run, error) {
	row := pool.QueryRow(ctx, `
		SELECT id, correlation_id, river_job_id, status, domain, task_types, difficulty,
		       qa_reasons, qa_categories, failure, problem_id,
		       created_at, started_at, finished_at
		FROM generation_runs
		WHERE river_job_id = $1`, riverJobID)
	return scanRun(row)
}

// ListNonTerminalRuns identifies records that may need recovery after the
// worker process restarts or crashes.
func ListNonTerminalRuns(ctx context.Context, pool *pgxpool.Pool) ([]Run, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, correlation_id, river_job_id, status, domain, task_types, difficulty,
		       qa_reasons, qa_categories, failure, problem_id,
		       created_at, started_at, finished_at
		FROM generation_runs
		WHERE status IN ($1, $2)
		ORDER BY created_at ASC`, RunStatusQueued, RunStatusRunning)
	if err != nil {
		return nil, fmt.Errorf("generator: listing non-terminal runs: %w", err)
	}
	defer rows.Close()

	runs := make([]Run, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("generator: iterating non-terminal runs: %w", err)
	}
	return runs, nil
}

// ListRuns returns one page of runs, newest first, plus the total run count.
// It is the operator-facing history view; the id tiebreak keeps the order
// stable when created_at ties, so offset pages don't skip or repeat rows.
//
// Preconditions:
//   - limit > 0
//   - offset >= 0
func ListRuns(ctx context.Context, pool *pgxpool.Pool, limit, offset int) ([]Run, int, error) {
	var total int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM generation_runs`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("generator: listing runs: counting: %w", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT id, correlation_id, river_job_id, status, domain, task_types, difficulty,
		       qa_reasons, qa_categories, failure, problem_id,
		       created_at, started_at, finished_at
		FROM generation_runs
		ORDER BY created_at DESC, id DESC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("generator: listing runs: querying: %w", err)
	}
	defer rows.Close()

	runs := make([]Run, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, 0, err
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("generator: listing runs: iterating rows: %w", err)
	}
	return runs, total, nil
}

// MarkRunning records both the sampled seed and the start of pipeline work.
func MarkRunning(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID, seed generation.SeedParams) error {
	return updateActiveRun(ctx, pool, runID, `
		UPDATE generation_runs
		SET status = $2, domain = $3, task_types = $4, difficulty = $5,
		    started_at = COALESCE(started_at, now())
		WHERE id = $1 AND status = $6`,
		RunStatusRunning, string(seed.Domain), string(seed.TaskTypes), string(seed.Difficulty), RunStatusQueued,
	)
}

// MarkQueued reflects a rescued River job that will be attempted again.
func MarkQueued(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID) error {
	_, err := pool.Exec(ctx, `
		UPDATE generation_runs
		SET status = $2
		WHERE id = $1 AND status = $3`, runID, RunStatusQueued, RunStatusRunning)
	if err != nil {
		return fmt.Errorf("generator: marking run queued: %w", err)
	}
	return nil
}

// MarkRunningFromRiver reflects a River job that started before the process
// could update the application record.
func MarkRunningFromRiver(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID) error {
	_, err := pool.Exec(ctx, `
		UPDATE generation_runs
		SET status = $2, started_at = COALESCE(started_at, now())
		WHERE id = $1 AND status = $3`, runID, RunStatusRunning, RunStatusQueued)
	if err != nil {
		return fmt.Errorf("generator: marking River-started run running: %w", err)
	}
	return nil
}

// MarkRejected records QA feedback without retaining the generated files.
func MarkRejected(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID, result qa.Result) error {
	reasons, err := json.Marshal(result.Reasons)
	if err != nil {
		return fmt.Errorf("generator: marshaling QA reasons: %w", err)
	}
	categories, err := json.Marshal(result.Categories)
	if err != nil {
		return fmt.Errorf("generator: marshaling QA categories: %w", err)
	}
	return updateActiveRun(ctx, pool, runID, `
		UPDATE generation_runs
		SET status = $2, qa_reasons = $3, qa_categories = $4, finished_at = now()
		WHERE id = $1 AND status IN ($5, $6)`,
		RunStatusRejected, reasons, categories, RunStatusQueued, RunStatusRunning,
	)
}

// MarkSucceeded links the accepted problem to the run that created it.
func MarkSucceeded(ctx context.Context, pool *pgxpool.Pool, runID, problemID uuid.UUID) error {
	return updateActiveRun(ctx, pool, runID, `
		UPDATE generation_runs
		SET status = $2, problem_id = $3, finished_at = now()
		WHERE id = $1 AND status IN ($4, $5)`,
		RunStatusSucceeded, problemID, RunStatusQueued, RunStatusRunning,
	)
}

// MarkFailed records the terminal diagnostic that an operator needs to debug
// a discarded River job.
func MarkFailed(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID, failure string) error {
	return updateActiveRun(ctx, pool, runID, `
		UPDATE generation_runs
		SET status = $2, failure = $3, finished_at = now()
		WHERE id = $1 AND status IN ($4, $5)`,
		RunStatusFailed, failure, RunStatusQueued, RunStatusRunning,
	)
}

func updateActiveRun(ctx context.Context, pool *pgxpool.Pool, runID uuid.UUID, query string, args ...any) error {
	args = append([]any{runID}, args...)
	result, err := pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("generator: updating run: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("generator: updating run %s: %w", runID, pgx.ErrNoRows)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRun(row rowScanner) (Run, error) {
	var (
		run               Run
		domain, taskTypes *string
		difficulty        *string
		qaReasonsJSON     []byte
		qaCategoriesJSON  []byte
	)
	if err := row.Scan(
		&run.ID, &run.CorrelationID, &run.RiverJobID, &run.Status, &domain, &taskTypes, &difficulty,
		&qaReasonsJSON, &qaCategoriesJSON, &run.Failure, &run.ProblemID,
		&run.CreatedAt, &run.StartedAt, &run.FinishedAt,
	); err != nil {
		return Run{}, err
	}
	if domain != nil && taskTypes != nil && difficulty != nil {
		run.Seed = &Seed{
			Domain:     generation.Domain(*domain),
			TaskTypes:  generation.TaskTypes(*taskTypes),
			Difficulty: generation.Difficulty(*difficulty),
		}
	}
	if err := json.Unmarshal(qaReasonsJSON, &run.QAReasons); err != nil {
		return Run{}, fmt.Errorf("generator: decoding QA reasons: %w", err)
	}
	if err := json.Unmarshal(qaCategoriesJSON, &run.QACategories); err != nil {
		return Run{}, fmt.Errorf("generator: decoding QA categories: %w", err)
	}
	return run, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// reconcileRunStatus repairs a run that was left queued or running if River
// has a terminal view of its job. It returns true when a database update is
// needed.
func reconcileRunStatus(run Run, job *rivertype.JobRow) (RunStatus, string, bool) {
	if run.Status.terminal() {
		return run.Status, "", false
	}

	switch job.State {
	case rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateScheduled, rivertype.JobStateRetryable:
		return RunStatusQueued, "", run.Status != RunStatusQueued
	case rivertype.JobStateRunning:
		return RunStatusRunning, "", run.Status != RunStatusRunning
	case rivertype.JobStateDiscarded, rivertype.JobStateCancelled:
		return RunStatusFailed, riverFailure(job), true
	case rivertype.JobStateCompleted:
		return RunStatusFailed, "River completed the job without recording a terminal generation result", true
	default:
		return run.Status, "", false
	}
}

func riverFailure(job *rivertype.JobRow) string {
	if len(job.Errors) == 0 {
		return fmt.Sprintf("River job entered %q without an error message", job.State)
	}
	return job.Errors[len(job.Errors)-1].Error
}
