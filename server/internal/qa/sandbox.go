package qa

import (
	"context"
	"fmt"

	"github.com/osiobomighie/onsite/server/internal/grading"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

// Judge0 execution limits, per the doc's mitigation guidance to never rely
// on Judge0's own defaults.
const (
	submissionCPUTimeSeconds = 10
	submissionMemoryKB       = 256000
)

// judge0StatusAccepted is Judge0's status id for "the submission ran to
// completion with exit code 0" — any other terminal status (a runtime
// error, time limit exceeded, etc.) means the run script itself failed,
// which is worth logging in full to diagnose, since it's distinct from
// "tests failed" (which still exits the script cleanly).
const judge0StatusAccepted = 3

// runSuite packages implementation (either the reference source files or
// the starter files) with tests as Judge0 additional files, submits the
// shared test-runner script as the entry point, and parses the resulting
// "PASS"/"FAIL" lines into a map of "path::test_name" test ids to whether
// each one passed. The returned stderr is the run's raw combined output,
// carrying one delimited traceback per failing/crashed test — see
// stderrForTestID in harness.go for how a caller pulls one test's traceback
// back out of it.
//
// A non-Accepted terminal status is treated as an error here specifically
// because this package is grading the reference solution or the transform
// agent's own starter code — either one failing to reach Accepted is a
// pipeline defect worth surfacing as a hard failure, unlike candidate
// grading (internal/submissions), where the same status is a legitimate
// graded outcome.
func runSuite(ctx context.Context, client *judge0.Client, implementation, tests []problems.ProblemFile) (outcomes map[string]bool, stderr string, err error) {
	result, parsed, err := grading.Run(ctx, client, implementation, tests, judge0.Limits{
		CPUTimeSeconds: submissionCPUTimeSeconds,
		MemoryKB:       submissionMemoryKB,
	})
	if err != nil {
		return nil, "", err
	}

	if result.StatusID != judge0StatusAccepted {
		zap.L().Warn("qa: submission did not reach Accepted status",
			zap.Int("status_id", result.StatusID),
			zap.String("status_description", result.StatusDescription),
			zap.String("stdout", result.Stdout),
			zap.String("stderr", result.Stderr),
			zap.String("compile_output", result.CompileOutput),
		)
		// A non-Accepted status (time limit exceeded, runtime error, etc.)
		// means the run script itself never finished normally — the runner
		// script prints nothing but PASS/FAIL lines and always exits 0 when
		// it does run, so stdout here is not a trustworthy source of test
		// outcomes and must not be parsed as if it were.
		return nil, "", fmt.Errorf("submission did not reach Accepted status: %d %s (stderr=%q compile_output=%q)",
			result.StatusID, result.StatusDescription, result.Stderr, result.CompileOutput)
	}

	outcomes = map[string]bool(parsed)
	if len(outcomes) == 0 {
		zap.L().Warn("qa: no test outcomes parsed from submission output",
			zap.Int("status_id", result.StatusID),
			zap.String("stdout", result.Stdout),
			zap.String("stderr", result.Stderr),
		)
	}

	return outcomes, result.Stderr, nil
}
