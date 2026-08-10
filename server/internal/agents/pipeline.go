package agents

import (
	"context"
	"fmt"
	"sync"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai/provider"
)

// GeneratePipeline runs the full content-generation pipeline for one sampled
// seed: a reference implementation, followed by transform and test-suite
// generation. Transform and test-suite both depend only on the reference
// output — neither reads the other's — so they run concurrently.
//
// Side effects:
//   - None. Files are returned in memory only; nothing is persisted.
//
// Signals:
//   - Any error from GenerateReference, GenerateTransform, or
//     GenerateTestSuite is wrapped with which stage failed and returned.
func GeneratePipeline(ctx context.Context, model provider.LanguageModel, seed generation.SeedParams) ([]problems.ProblemFile, error) {
	referenceFiles, err := GenerateReference(ctx, model, seed)
	if err != nil {
		return nil, fmt.Errorf("agents: reference implementation generation failed: %w", err)
	}

	var (
		transformFiles, testSuiteFiles []problems.ProblemFile
		transformErr, testSuiteErr     error
		wg                             sync.WaitGroup
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		transformFiles, transformErr = GenerateTransform(ctx, model, cloneFiles(referenceFiles), seed.TaskTypes)
	}()
	go func() {
		defer wg.Done()
		testSuiteFiles, testSuiteErr = GenerateTestSuite(ctx, model, cloneFiles(referenceFiles))
	}()
	wg.Wait()

	if transformErr != nil {
		return nil, fmt.Errorf("agents: transform generation failed: %w", transformErr)
	}
	if testSuiteErr != nil {
		return nil, fmt.Errorf("agents: test suite generation failed: %w", testSuiteErr)
	}

	return mergeFiles(referenceFiles, transformFiles, testSuiteFiles), nil
}

// mergeFiles combines the reference implementation's own files with the new
// files each downstream branch produced. transformFiles and testSuiteFiles
// are each a full copy of referenceFiles with that branch's new files
// appended (see GenerateTransform/GenerateTestSuite) — only the new,
// branch-specific files are pulled out here, so the reference/spec files
// don't end up duplicated in the merged result.
func mergeFiles(referenceFiles, transformFiles, testSuiteFiles []problems.ProblemFile) []problems.ProblemFile {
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
	return merged
}

// cloneFiles returns an independent copy of files, safe to hand to a
// concurrent agent call that will append its own results onto it — appending
// to a shared backing array from two goroutines at once would race.
func cloneFiles(files []problems.ProblemFile) []problems.ProblemFile {
	clone := make([]problems.ProblemFile, len(files))
	copy(clone, files)
	return clone
}
