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

const llmStageTimeout = 4 * time.Minute

// GeneratePipeline runs the full content-generation pipeline for one sampled
// seed: a reference implementation, followed by transform and test-suite
// generation (concurrent — both depend only on the reference output, not on
// each other), followed by the QA harness gate.
//
// Side effects:
//   - Calls out to judge0Client while running the QA harness gate. No files
//     are persisted anywhere; everything else is in memory only.
//
// Signals:
//   - Any error from GenerateReference, GenerateTransform, GenerateTestSuite,
//     or qa.RunHarness (Judge0/infra failures, not gate failures) is wrapped
//     with which stage failed and returned.
//   - Transform's self-reported changed method(s) not matching a key in
//     test-suite's method_tests mapping → error, before the harness ever
//     runs — the harness cannot verify a starter's failures against a
//     mapping that doesn't cover them.
//   - A failed QA gate (reference fails a test, starter crashes, starter
//     fails the wrong tests) is reported in the returned qa.Result, not as
//     an error.
func GeneratePipeline(ctx context.Context, model provider.LanguageModel, judge0Client *judge0.Client, seed generation.SeedParams) ([]problems.ProblemFile, qa.Result, error) {
	var referenceFiles []problems.ProblemFile
	err := runLLMStage(ctx, "reference implementation generation", llmStageTimeout, func(stageCtx context.Context) error {
		var generateErr error
		referenceFiles, generateErr = GenerateReference(stageCtx, model, seed)
		return generateErr
	})
	if err != nil {
		return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	var (
		transformResult TransformResult
		testSuiteResult TestSuiteResult
	)

	err = runParallelLLMStages(ctx, llmStageTimeout,
		func(stageCtx context.Context) error {
			var generateErr error
			transformResult, generateErr = GenerateTransform(stageCtx, model, cloneFiles(referenceFiles), seed.TaskTypes, seed.Difficulty)
			return generateErr
		},
		func(stageCtx context.Context) error {
			var generateErr error
			testSuiteResult, generateErr = GenerateTestSuite(stageCtx, model, cloneFiles(referenceFiles))
			return generateErr
		},
	)
	if err != nil {
		return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	if err := validateMethodAlignment(transformResult.ChangedMethods, testSuiteResult.MethodTests); err != nil {
		return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	mergedFiles, err := mergeFiles(referenceFiles, transformResult.Files, testSuiteResult.Files)
	if err != nil {
		return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	harnessResult, err := qa.RunHarness(ctx, judge0Client, mergedFiles, transformResult.ChangedMethods, testSuiteResult.MethodTests)
	if err != nil {
		return nil, qa.Result{}, fmt.Errorf("agents: QA harness failed: %w", err)
	}

	return mergedFiles, harnessResult, nil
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

// runParallelLLMStages cancels the sibling as soon as either stage fails. It
// returns the first observed failure rather than a cancellation propagated
// from the sibling, preserving the operator-facing root cause.
func runParallelLLMStages(ctx context.Context, timeout time.Duration, transform, testSuite func(context.Context) error) error {
	parallelCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct{ err error }
	results := make(chan result, 2)
	go func() { results <- result{err: runLLMStage(parallelCtx, "transform generation", timeout, transform)} }()
	go func() { results <- result{err: runLLMStage(parallelCtx, "test suite generation", timeout, testSuite)} }()

	first := <-results
	if first.err != nil {
		cancel()
		<-results
		return first.err
	}

	second := <-results
	return second.err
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
// files each downstream branch produced. transformFiles and testSuiteFiles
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
func mergeFiles(referenceFiles, transformFiles, testSuiteFiles []problems.ProblemFile) ([]problems.ProblemFile, error) {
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

	for _, f := range merged {
		if !problems.ValidPath(f.Path) {
			return nil, fmt.Errorf("file with role %q has an unsafe path: %q", f.Role, f.Path)
		}
	}

	return merged, nil
}

// cloneFiles returns an independent copy of files, safe to hand to a
// concurrent agent call that will append its own results onto it — appending
// to a shared backing array from two goroutines at once would race.
func cloneFiles(files []problems.ProblemFile) []problems.ProblemFile {
	clone := make([]problems.ProblemFile, len(files))
	copy(clone, files)
	return clone
}
