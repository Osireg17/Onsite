package agents

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/qa"
	"github.com/zendev-sh/goai/provider"
)

// maxHarnessRetries bounds how many times each QA harness failure category
// (reference, transform, test-suite) triggers a regeneration of the agent
// responsible before the pipeline gives up. Separate from maxRepairAttempts
// in package generation, which bounds a different failure mode (a single
// model call's response failing to decode) — this bounds "the content the
// model produced is wrong", not "the response was malformed".
const maxHarnessRetries = 3

// GeneratePipeline runs the full content-generation pipeline for one sampled
// seed: a reference implementation, followed by transform and test-suite
// generation (concurrent — both depend only on the reference output, not on
// each other), followed by the QA harness gate.
//
// If the harness gate fails, the agent responsible for the failure (per its
// Category — see qa.Result) is regenerated and the gate re-run. A reference
// failure regenerates transform and test-suite too, since both were built
// from the now-discarded reference; a transform or test-suite failure only
// regenerates that one agent. Each category gets its own retry budget
// (maxHarnessRetries); the moment any single category exhausts its budget,
// the pipeline stops and returns the last failing qa.Result, same shape as
// a one-shot failure.
//
// Side effects:
//   - Calls out to judge0Client while running the QA harness gate. No files
//     are persisted anywhere; everything else is in memory only.
//
// Signals:
//   - Any error from GenerateReference, GenerateTransform, GenerateTestSuite,
//     or qa.RunHarness (Judge0/infra failures, not gate failures) is wrapped
//     with which stage failed and returned immediately — infra errors are
//     never retried by this loop, unlike gate failures.
//   - Transform's self-reported changed method(s) not matching a key in
//     test-suite's method_tests mapping → error, before the harness ever
//     runs — the harness cannot verify a starter's failures against a
//     mapping that doesn't cover them.
//   - A failed QA gate, after exhausting the responsible category's retry
//     budget, is reported in the returned qa.Result, not as an error.
func GeneratePipeline(ctx context.Context, model provider.LanguageModel, judge0Client *judge0.Client, seed generation.SeedParams) ([]problems.ProblemFile, qa.Result, error) {
	referenceFiles, transformResult, testSuiteResult, err := generateAll(ctx, model, seed)
	if err != nil {
		return nil, qa.Result{}, err
	}

	mergedFiles, err := mergeFiles(referenceFiles, transformResult.Files, testSuiteResult.Files)
	if err != nil {
		return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
	}

	retries := map[qa.Category]int{}

	for {
		harnessResult, err := qa.RunHarness(ctx, judge0Client, mergedFiles, transformResult.ChangedMethods, testSuiteResult.MethodTests)
		if err != nil {
			return nil, qa.Result{}, fmt.Errorf("agents: QA harness failed: %w", err)
		}
		if harnessResult.Passed {
			return mergedFiles, harnessResult, nil
		}

		category := harnessResult.Categories[0]
		if retries[category] >= maxHarnessRetries {
			return mergedFiles, harnessResult, nil
		}
		retries[category]++

		switch category {
		case qa.CategoryReferenceCrashed, qa.CategoryReference:
			referenceFiles, transformResult, testSuiteResult, err = generateAll(ctx, model, seed)
		case qa.CategoryTestCoverage:
			testSuiteResult, err = GenerateTestSuite(ctx, model, cloneFiles(referenceFiles))
			if err != nil {
				err = fmt.Errorf("agents: test suite generation failed: %w", err)
			}
		default:
			transformResult, err = GenerateTransform(ctx, model, cloneFiles(referenceFiles), seed.TaskTypes, seed.Difficulty)
			if err != nil {
				err = fmt.Errorf("agents: transform generation failed: %w", err)
			}
		}
		if err != nil {
			return nil, qa.Result{}, err
		}

		if err := validateMethodAlignment(transformResult.ChangedMethods, testSuiteResult.MethodTests); err != nil {
			return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
		}

		mergedFiles, err = mergeFiles(referenceFiles, transformResult.Files, testSuiteResult.Files)
		if err != nil {
			return nil, qa.Result{}, fmt.Errorf("agents: %w", err)
		}
	}
}

// generateAll runs the reference implementation, then transform and
// test-suite generation concurrently against it (both depend only on the
// reference output, not on each other). Used both for the pipeline's first
// attempt and to regenerate all three when a reference-category harness
// failure invalidates the transform/test-suite built from the old reference.
func generateAll(ctx context.Context, model provider.LanguageModel, seed generation.SeedParams) ([]problems.ProblemFile, TransformResult, TestSuiteResult, error) {
	referenceFiles, err := GenerateReference(ctx, model, seed)
	if err != nil {
		return nil, TransformResult{}, TestSuiteResult{}, fmt.Errorf("agents: reference implementation generation failed: %w", err)
	}

	var (
		transformResult            TransformResult
		testSuiteResult            TestSuiteResult
		transformErr, testSuiteErr error
		wg                         sync.WaitGroup
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		transformResult, transformErr = GenerateTransform(ctx, model, cloneFiles(referenceFiles), seed.TaskTypes, seed.Difficulty)
	}()
	go func() {
		defer wg.Done()
		testSuiteResult, testSuiteErr = GenerateTestSuite(ctx, model, cloneFiles(referenceFiles))
	}()
	wg.Wait()

	if transformErr != nil {
		return nil, TransformResult{}, TestSuiteResult{}, fmt.Errorf("agents: transform generation failed: %w", transformErr)
	}
	if testSuiteErr != nil {
		return nil, TransformResult{}, TestSuiteResult{}, fmt.Errorf("agents: test suite generation failed: %w", testSuiteErr)
	}

	if err := validateMethodAlignment(transformResult.ChangedMethods, testSuiteResult.MethodTests); err != nil {
		return nil, TransformResult{}, TestSuiteResult{}, fmt.Errorf("agents: %w", err)
	}

	return referenceFiles, transformResult, testSuiteResult, nil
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
