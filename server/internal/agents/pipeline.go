package agents

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/qa"
	"github.com/zendev-sh/goai/provider"
)

const llmStageTimeout = 5 * time.Minute

// maxProblemStatementRetries is how many times a statement the verifier
// rejected is rewritten, with the verifier's feedback, before the whole
// problem is discarded. So the verifier runs at most
// maxProblemStatementRetries+1 times.
const maxProblemStatementRetries = 2

// GeneratePipeline runs the full content-generation pipeline for one sampled
// seed: a reference implementation, followed by transform generation, then
// the candidate-facing problem statement (written from the starter code, so
// it can describe what the transform actually broke), then test-suite
// generation seeded with the transform's changed-method names
// (never its code or the nature of the change, so the test suite stays
// blind to the defect itself), followed by the QA harness gate, then a check
// of the problem statement against the starter's real failures.
//
// Side effects:
//   - Calls out to judge0Client while running the QA harness gate. No files
//     are persisted anywhere; everything else is in memory only.
//
// Signals:
//   - Any error from GenerateReference, GenerateTransform,
//     GenerateProblemStatement, VerifyProblemStatement, GenerateTestSuite, or
//     qa.RunHarness (Judge0/infra failures, not gate failures) is wrapped
//     with which stage failed and returned.
//   - Transform's self-reported changed method(s) not matching a key in
//     test-suite's method_tests mapping → error, before the harness ever
//     runs — the harness cannot verify a starter's failures against a
//     mapping that doesn't cover them.
//   - A failed QA gate (reference fails a test, starter crashes, starter
//     fails the wrong tests) is reported in the returned qa.Result, not as
//     an error.
//   - A problem statement the verifier still rejects after
//     maxProblemStatementRetries rewrites is reported the same way, under
//     qa.CategoryProblemStatement. The verifier only runs once the harness
//     passes, since it needs the starter's real failures.
func GeneratePipeline(ctx context.Context, model provider.LanguageModel, judge0Client *judge0.Client, seed generation.SeedParams) ([]problems.ProblemFile, string, qa.Result, error) {
	var referenceResult ReferenceResult
	err := runLLMStage(ctx, "reference implementation generation", llmStageTimeout, func(stageCtx context.Context) error {
		var generateErr error
		referenceResult, generateErr = GenerateReference(stageCtx, model, seed)
		return generateErr
	})
	if err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: %w", err)
	}
	referenceFiles := referenceResult.Files

	var (
		transformResult TransformResult
		testSuiteResult TestSuiteResult
	)

	err = runLLMStage(ctx, "transform generation", llmStageTimeout, func(stageCtx context.Context) error {
		var generateErr error
		transformResult, generateErr = GenerateTransform(stageCtx, model, cloneFiles(referenceFiles), seed.TaskTypes, seed.Difficulty)
		return generateErr
	})
	if err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	var problemFile problems.ProblemFile
	err = runLLMStage(ctx, "problem statement generation", llmStageTimeout, func(stageCtx context.Context) error {
		var generateErr error
		problemFile, generateErr = GenerateProblemStatement(stageCtx, model, cloneFiles(transformResult.Files), seed.TaskTypes, transformResult.ChangedMethods, nil)
		return generateErr
	})
	if err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	err = runLLMStage(ctx, "test suite generation", llmStageTimeout, func(stageCtx context.Context) error {
		var generateErr error
		testSuiteResult, generateErr = GenerateTestSuite(stageCtx, model, cloneFiles(referenceFiles), transformResult.ChangedMethods)
		return generateErr
	})
	if err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	if err := validateMethodAlignment(transformResult.ChangedMethods, testSuiteResult.MethodTests); err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	mergedFiles, err := mergeFiles(referenceFiles, transformResult.Files, testSuiteResult.Files, problemFile)
	if err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	harnessResult, err := qa.RunHarness(ctx, judge0Client, mergedFiles, transformResult.ChangedMethods, testSuiteResult.MethodTests)
	if err != nil {
		return nil, "", qa.Result{}, fmt.Errorf("agents: QA harness failed: %w", err)
	}

	if !harnessResult.Passed {
		return mergedFiles, referenceResult.Title, harnessResult, nil
	}

	finalStatement, rejectionReasons, err := refineProblemStatement(ctx, model, mergedFiles, problemFile, seed.TaskTypes, transformResult.ChangedMethods, harnessResult.StarterFailures)
	if err != nil {
		return nil, "", qa.Result{}, err
	}
	if len(rejectionReasons) > 0 {
		categories := make([]qa.Category, len(rejectionReasons))
		for i := range categories {
			categories[i] = qa.CategoryProblemStatement
		}
		return mergedFiles, referenceResult.Title, qa.Result{
			Passed:     false,
			Reasons:    rejectionReasons,
			Categories: categories,
		}, nil
	}
	for i := range mergedFiles {
		if mergedFiles[i].Role == problems.RoleProblem {
			mergedFiles[i] = finalStatement
		}
	}

	return mergedFiles, referenceResult.Title, harnessResult, nil
}

// refineProblemStatement checks the problem statement against the starter's
// real test failures and, while the verifier rejects it, rewrites it with the
// verifier's feedback — at most maxProblemStatementRetries times.
//
// Returns the accepted statement and no reasons, or the last statement and
// one reason per unresolved verifier complaint once the retries run out; the
// caller turns those into a rejected generation. An error means a stage could
// not run at all (provider failure, timeout), not that the statement was
// rejected.
func refineProblemStatement(ctx context.Context, model provider.LanguageModel, files []problems.ProblemFile, statement problems.ProblemFile, taskTypes generation.TaskTypes, changedMethods []string, failures []qa.StarterFailure) (problems.ProblemFile, []string, error) {
	for attempt := 0; ; attempt++ {
		var verdict ProblemVerification
		err := runLLMStage(ctx, "problem statement verification", llmStageTimeout, func(stageCtx context.Context) error {
			var verifyErr error
			verdict, verifyErr = VerifyProblemStatement(stageCtx, model, files, statement.Content, changedMethods, failures)
			return verifyErr
		})
		if err != nil {
			return problems.ProblemFile{}, nil, fmt.Errorf("agents: %w", err)
		}
		if verdict.Passed {
			return statement, nil, nil
		}

		if attempt == maxProblemStatementRetries {
			// One reason per complaint, so qa.Result's parallel Reasons and
			// Categories slices stay the same length.
			reasons := make([]string, len(verdict.Mismatches))
			for i, mismatch := range verdict.Mismatches {
				reasons[i] = fmt.Sprintf("problem statement still rejected after %d rewrite(s): %s", maxProblemStatementRetries, mismatch)
			}
			return statement, reasons, nil
		}

		err = runLLMStage(ctx, "problem statement rewrite", llmStageTimeout, func(stageCtx context.Context) error {
			var generateErr error
			statement, generateErr = GenerateProblemStatement(stageCtx, model, files, taskTypes, changedMethods, verdict.Mismatches)
			return generateErr
		})
		if err != nil {
			return problems.ProblemFile{}, nil, fmt.Errorf("agents: %w", err)
		}
	}
}

// runLLMStage gives one model-backed pipeline stage a bounded share of the
// job's total timeout. A parent deadline remains authoritative when it is
// sooner than the stage deadline.
func runLLMStage(ctx context.Context, name string, timeout time.Duration, generate func(context.Context) error) error {
	parentDeadline, hasParentDeadline := ctx.Deadline()
	stageDeadline := time.Now().Add(timeout)
	stageCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := generate(stageCtx)
	if err == nil {
		return nil
	}
	if errors.Is(stageCtx.Err(), context.DeadlineExceeded) && (!hasParentDeadline || stageDeadline.Before(parentDeadline)) {
		return fmt.Errorf("%s timed out after %s: %w", name, timeout, err)
	}
	return fmt.Errorf("%s failed: %w", name, err)
}

// validateMethodAlignment checks that every method the transform agent
// reported changing is a key test-suite's method_tests mapping — the two
// come from separate model calls that never see each other's output, so
// they can disagree.
func validateMethodAlignment(changedMethods []string, methodTests map[string][]string) error {
	var unaligned []string
	for _, m := range changedMethods {
		if _, ok := methodTests[m]; !ok {
			unaligned = append(unaligned, m)
		}
	}
	if len(unaligned) == 0 {
		return nil
	}
	sort.Strings(unaligned)
	return fmt.Errorf("transform's changed method(s) %v are not present in the test suite's method_tests mapping", unaligned)
}

// mergeFiles combines the reference implementation's own files with the new
// files each downstream branch produced, plus the problem statement.
// transformFiles and testSuiteFiles
// are each a full copy of referenceFiles with that branch's new files
// appended (see GenerateTransform/GenerateTestSuite) — only the new,
// branch-specific files are pulled out here, so the reference/spec files
// don't end up duplicated in the merged result.
//
// Every file's Path came from an LLM call, so it's validated here — the one
// place every downstream consumer (the QA harness's Judge0 zip, the rejected-
// generation debug dump) draws its files from — rather than trusting each
// consumer to check it independently.
//
// Signals:
//   - Any file's Path is empty, absolute, or escapes its base via ".." → error.
func mergeFiles(referenceFiles, transformFiles, testSuiteFiles []problems.ProblemFile, problemFile problems.ProblemFile) ([]problems.ProblemFile, error) {
	merged := cloneFiles(referenceFiles)
	for _, f := range transformFiles {
		if f.Role == problems.RoleStarter {
			merged = append(merged, f)
		}
	}
	for _, f := range testSuiteFiles {
		if f.Role == problems.RoleTest {
			merged = append(merged, f)
		}
	}
	merged = append(merged, problemFile)

	for _, f := range merged {
		if !problems.ValidPath(f.Path) {
			return nil, fmt.Errorf("file with role %q has an unsafe path: %q", f.Role, f.Path)
		}
	}

	return merged, nil
}

// cloneFiles returns an independent copy of files, safe to hand to an agent
// call that will append its own results onto it — both transform and
// test-suite start from the same referenceFiles backing array, so without
// cloning, one's append could alias or mutate the array the other reads from.
func cloneFiles(files []problems.ProblemFile) []problems.ProblemFile {
	clone := make([]problems.ProblemFile, len(files))
	copy(clone, files)
	return clone
}
