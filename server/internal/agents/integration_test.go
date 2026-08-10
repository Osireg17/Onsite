//go:build integration

// This file's test exercises the full generation pipeline end-to-end via
// GeneratePipeline (reference, then transform and test-suite concurrently)
// against a real model. It's guarded by the "integration" build tag since
// it's slow, costs real API spend, and produces non-deterministic output —
// none of which belong in the default `go test ./...` run. Only structural
// invariants are asserted (the same shape rules each agent already
// self-enforces); behavioral correctness (does the injected bug actually
// break a test, does the reference actually pass) requires executing the
// generated code in a sandbox, which isn't wired up yet.
//
// Run explicitly with:
//
//	go test -tags=integration ./internal/agents/... -run TestGenerationPipeline_Integration -v
//
// Add -race to also check the concurrent transform/test-suite fan-out.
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

	files, err := GeneratePipeline(context.Background(), model, seed)
	if err != nil {
		t.Fatalf("GeneratePipeline failed: %v", err)
	}
	assertPipelineShape(t, files)
}

func assertPipelineShape(t *testing.T, files []problems.ProblemFile) {
	t.Helper()

	sourceByPath := make(map[string]problems.ProblemFile)
	starterByPath := make(map[string]problems.ProblemFile)
	specCount, testCount := 0, 0

	for _, f := range files {
		switch f.Role {
		case problems.RoleSource:
			if f.Content == "" {
				t.Errorf("source file %q has empty content", f.Path)
			}
			sourceByPath[f.Path] = f
		case problems.RoleSpec:
			specCount++
		case problems.RoleStarter:
			starterByPath[f.Path] = f
		case problems.RoleTest:
			testCount++
		}
	}

	if len(sourceByPath) == 0 {
		t.Error("expected at least one source file, got none")
	}
	if specCount != 1 {
		t.Errorf("expected exactly one spec file, got %d", specCount)
	}
	if testCount == 0 {
		t.Error("expected at least one test file, got none")
	}

	if len(starterByPath) != len(sourceByPath) {
		t.Errorf("expected a starter counterpart for all %d source files, got %d", len(sourceByPath), len(starterByPath))
	}
	changed := 0
	for path, source := range sourceByPath {
		starter, ok := starterByPath[path]
		if !ok {
			t.Errorf("source file %q has no starter counterpart", path)
			continue
		}
		if starter.Content != source.Content {
			changed++
		}
	}
	if changed == 0 {
		t.Error("expected at least one starter file to differ from its source counterpart, none did")
	}
}
