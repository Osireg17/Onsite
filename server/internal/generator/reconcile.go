package generator

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// ReconcileNonTerminalRuns makes the run ledger reflect River after a process
// restart or a status-recording failure. It is safe to call repeatedly.
func ReconcileNonTerminalRuns(ctx context.Context, pool *pgxpool.Pool, riverClient *river.Client[pgx.Tx]) error {
	runs, err := ListNonTerminalRuns(ctx, pool)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if _, err := ReconcileRun(ctx, pool, riverClient, run); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileRun makes one run's durable status agree with the current River
// job state and returns the refreshed record.
func ReconcileRun(ctx context.Context, pool *pgxpool.Pool, riverClient *river.Client[pgx.Tx], run Run) (Run, error) {
	job, err := riverClient.JobGet(ctx, run.RiverJobID)
	if err != nil {
		if errors.Is(err, rivertype.ErrNotFound) {
			if markErr := MarkFailed(ctx, pool, run.ID, "River job record no longer exists"); markErr != nil {
				return Run{}, markErr
			}
			return GetRun(ctx, pool, run.ID)
		}
		return Run{}, fmt.Errorf("generator: retrieving River job %d: %w", run.RiverJobID, err)
	}

	status, failure, changed := ReconcileRunStatus(run, job)
	if !changed {
		return run, nil
	}

	var updateErr error
	switch status {
	case RunStatusQueued:
		updateErr = MarkQueued(ctx, pool, run.ID)
	case RunStatusRunning:
		updateErr = MarkRunningFromRiver(ctx, pool, run.ID)
	case RunStatusFailed:
		updateErr = MarkFailed(ctx, pool, run.ID, failure)
	default:
		return Run{}, fmt.Errorf("generator: unsupported reconciled status %q", status)
	}
	if updateErr != nil {
		return Run{}, updateErr
	}
	return GetRun(ctx, pool, run.ID)
}

// ReconcileRunStatus is kept separate from storage so every River lifecycle
// mapping can be exercised without a database.
func ReconcileRunStatus(run Run, job *rivertype.JobRow) (RunStatus, string, bool) {
	return reconcileRunStatus(run, job)
}
