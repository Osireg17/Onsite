package generator

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river/rivertype"
)

func TestWorkerTimeoutIsFifteenMinutes(t *testing.T) {
	worker := &Worker{}
	if got := worker.Timeout(nil); got != 15*time.Minute {
		t.Fatalf("Worker.Timeout() = %s, want 15m", got)
	}
}

func TestFailurePersistenceContextIsIndependentAndBounded(t *testing.T) {
	workCtx, cancelWork := context.WithCancel(context.Background())
	cancelWork()
	if workCtx.Err() == nil {
		t.Fatal("expected cancelled work context")
	}

	persistenceCtx, cancelPersistence := failurePersistenceContext()
	defer cancelPersistence()
	if persistenceCtx.Err() != nil {
		t.Fatalf("failure persistence context unexpectedly ended: %v", persistenceCtx.Err())
	}
	deadline, ok := persistenceCtx.Deadline()
	if !ok {
		t.Fatal("failure persistence context has no deadline")
	}
	if remaining := time.Until(deadline); remaining <= 0 || remaining > failurePersistenceTimeout {
		t.Fatalf("failure persistence deadline has %s remaining, want (0, %s]", remaining, failurePersistenceTimeout)
	}
}

func TestGenerateJobArgs_InsertOptsUsesOneAttemptAndActiveStates(t *testing.T) {
	opts := (GenerateJobArgs{}).InsertOpts()
	if opts.MaxAttempts != 1 {
		t.Fatalf("MaxAttempts = %d, want 1", opts.MaxAttempts)
	}

	for _, state := range []rivertype.JobState{
		rivertype.JobStateAvailable,
		rivertype.JobStatePending,
		rivertype.JobStateScheduled,
		rivertype.JobStateRunning,
		rivertype.JobStateRetryable,
	} {
		if !containsJobState(opts.UniqueOpts.ByState, state) {
			t.Errorf("unique states do not include %q", state)
		}
	}
}

func TestReconcileRunStatus(t *testing.T) {
	run := Run{ID: uuid.New(), Status: RunStatusQueued}
	tests := []struct {
		name        string
		current     RunStatus
		riverState  rivertype.JobState
		errors      []rivertype.AttemptError
		wantStatus  RunStatus
		wantFailure string
		wantChanged bool
	}{
		{
			name:        "available remains queued",
			current:     RunStatusQueued,
			riverState:  rivertype.JobStateAvailable,
			wantStatus:  RunStatusQueued,
			wantChanged: false,
		},
		{
			name:        "rescued job becomes queued",
			current:     RunStatusRunning,
			riverState:  rivertype.JobStateAvailable,
			wantStatus:  RunStatusQueued,
			wantChanged: true,
		},
		{
			name:        "running job becomes running",
			current:     RunStatusQueued,
			riverState:  rivertype.JobStateRunning,
			wantStatus:  RunStatusRunning,
			wantChanged: true,
		},
		{
			name:       "discarded job records latest failure",
			current:    RunStatusRunning,
			riverState: rivertype.JobStateDiscarded,
			errors: []rivertype.AttemptError{
				{Error: "first failure"},
				{Error: "latest failure"},
			},
			wantStatus:  RunStatusFailed,
			wantFailure: "latest failure",
			wantChanged: true,
		},
		{
			name:        "completed job without result fails visibly",
			current:     RunStatusRunning,
			riverState:  rivertype.JobStateCompleted,
			wantStatus:  RunStatusFailed,
			wantFailure: "River completed the job without recording a terminal generation result",
			wantChanged: true,
		},
		{
			name:        "terminal application result is never overwritten",
			current:     RunStatusRejected,
			riverState:  rivertype.JobStateDiscarded,
			wantStatus:  RunStatusRejected,
			wantChanged: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run.Status = tt.current
			status, failure, changed := ReconcileRunStatus(run, &rivertype.JobRow{
				State:  tt.riverState,
				Errors: tt.errors,
			})
			if status != tt.wantStatus {
				t.Errorf("status = %q, want %q", status, tt.wantStatus)
			}
			if failure != tt.wantFailure {
				t.Errorf("failure = %q, want %q", failure, tt.wantFailure)
			}
			if changed != tt.wantChanged {
				t.Errorf("changed = %t, want %t", changed, tt.wantChanged)
			}
		})
	}
}

func TestRiverFailureDescribesMissingError(t *testing.T) {
	got := riverFailure(&rivertype.JobRow{State: rivertype.JobStateCancelled})
	want := `River job entered "cancelled" without an error message`
	if got != want {
		t.Fatalf("riverFailure() = %q, want %q", got, want)
	}
}

func containsJobState(states []rivertype.JobState, want rivertype.JobState) bool {
	for _, state := range states {
		if state == want {
			return true
		}
	}
	return false
}
