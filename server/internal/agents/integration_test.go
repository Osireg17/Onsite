//go:build integration

// This file's test exercises the full generation pipeline end-to-end
// (GenerateReference -> GenerateTransform -> GenerateTestSuite) against a
// real model. It's guarded by the "integration" build tag since it's slow,
// costs real API spend, and produces non-deterministic output — none of
// which belong in the default `go test ./...` run. Only structural
// invariants are asserted (the same shape rules each agent already
// self-enforces); behavioral correctness (does the injected bug actually
// break a test, does the reference actually pass) requires executing the
// generated code in a sandbox, which isn't wired up yet.
//
// Run explicitly with:
//
//	go test -tags=integration ./internal/agents/... -run TestGenerationPipeline_Integration -v
package agents

import (
	"context"
	"os"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai/provider/openai"
)

func TestGenerationPipeline_Integration(t *testing.T) {
	if os.Getenv("OPENAI_API_KEY") == "" {
		t.Skip("OPENAI_API_KEY not set; skipping live pipeline integration test")
	}

	model := openai.Chat("gpt-5.6-luna")
	seed := generation.SeedParams{
		Domain:     generation.DomainEdtech,
		TaskTypes:  generation.TaskBugFixStubCompletionFeatureExtension,
		Difficulty: generation.DifficultyMedium,
	}

	referenceFiles, err := GenerateReference(context.Background(), model, seed)
	if err != nil {
		t.Fatalf("GenerateReference failed: %v", err)
	}
	assertReferenceShape(t, referenceFiles)

	transformFiles, err := GenerateTransform(context.Background(), model, referenceFiles, seed.TaskTypes)
	if err != nil {
		t.Fatalf("GenerateTransform failed: %v", err)
	}
	assertTransformShape(t, referenceFiles, transformFiles)

	finalFiles, err := GenerateTestSuite(context.Background(), model, transformFiles)
	if err != nil {
		t.Fatalf("GenerateTestSuite failed: %v", err)
	}
	assertTestSuiteShape(t, transformFiles, finalFiles)
}

func assertReferenceShape(t *testing.T, files []problems.ProblemFile) {
	t.Helper()

	sourceCount, specCount := 0, 0
	for _, f := range files {
		switch f.Role {
		case problems.RoleSource:
			sourceCount++
			if f.Content == "" {
				t.Errorf("source file %q has empty content", f.Path)
			}
		case problems.RoleSpec:
			specCount++
		}
	}
	if sourceCount == 0 {
		t.Error("expected at least one source file, got none")
	}
	if specCount != 1 {
		t.Errorf("expected exactly one spec file, got %d", specCount)
	}
}

func assertTransformShape(t *testing.T, referenceFiles, transformFiles []problems.ProblemFile) {
	t.Helper()

	sourceByPath := make(map[string]problems.ProblemFile)
	for _, f := range referenceFiles {
		if f.Role == problems.RoleSource {
			sourceByPath[f.Path] = f
		}
	}

	starterByPath := make(map[string]problems.ProblemFile)
	changed := 0
	for _, f := range transformFiles {
		if f.Role != problems.RoleStarter {
			continue
		}
		starterByPath[f.Path] = f
		if source, ok := sourceByPath[f.Path]; ok && source.Content != f.Content {
			changed++
		}
	}

	if len(starterByPath) != len(sourceByPath) {
		t.Errorf("expected a starter counterpart for all %d source files, got %d", len(sourceByPath), len(starterByPath))
	}
	for path := range sourceByPath {
		if _, ok := starterByPath[path]; !ok {
			t.Errorf("source file %q has no starter counterpart", path)
		}
	}
	if changed == 0 {
		t.Error("expected at least one starter file to differ from its source counterpart, none did")
	}
}

func assertTestSuiteShape(t *testing.T, transformFiles, finalFiles []problems.ProblemFile) {
	t.Helper()

	existingPaths := make(map[string]bool, len(transformFiles))
	for _, f := range transformFiles {
		existingPaths[f.Path] = true
	}

	testCount := 0
	for _, f := range finalFiles {
		if !existingPaths[f.Path] {
			if f.Role != problems.RoleTest {
				t.Errorf("expected new file %q to have role %q, got %q", f.Path, problems.RoleTest, f.Role)
			}
			testCount++
		}
	}
	if testCount == 0 {
		t.Error("expected at least one new test file, got none")
	}
}
