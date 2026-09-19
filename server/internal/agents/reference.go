// Package agents implements the generation pipeline's agent stages —
// reference implementation, and (later) transform and test-suite agents —
// on top of the generation package's structured-output LLM wrapper.
package agents

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/observability/langfuse"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

// referenceAgentTraceName identifies this agent's traces in Langfuse,
// separate from other pipeline stages (transform, test-suite) that will
// share generation.GenerateStructured but trace under their own name.
const referenceAgentTraceName = "reference-implementation-agent"

// referenceAgentSystemPrompt is the stable role/output-format contract sent
// on every call, kept separate from the per-call task in buildPrompt so it
// stays identical across seeds — a prerequisite for provider-side prompt
// caching once we route through providers that support it. Kept in its own
// markdown file so prompt wording can be iterated on without touching Go
// code.
//
//go:embed prompts/reference.md
var referenceAgentSystemPrompt string

// maxShapeRetries bounds how many times we feed a structurally invalid (but
// schema-valid) response back to the model before giving up. This is
// separate from GenerateStructured's own decode-retry loop: that loop
// handles malformed JSON, this one handles well-formed JSON that doesn't
// satisfy this agent's own shape rules (see validateShape).
const maxShapeRetries = 3

// maxConsistencyRetries bounds how many reference artifacts may be generated
// after the consistency gate reports a semantic spec/code mismatch.
const maxConsistencyRetries = 3

// referenceOutput is the schema GenerateStructured decodes the model's
// response into.
type referenceOutput struct {
	Title string                 `json:"title"`
	Files []problems.ProblemFile `json:"files"`
}

// ReferenceResult is GenerateReference's return value: the reference file set
// alongside the problem's title. Mirrors TransformResult/TestSuiteResult's
// shape (files plus the one piece of stage-specific metadata downstream
// callers need).
type ReferenceResult struct {
	Title string
	Files []problems.ProblemFile
}

// GenerateReference produces a correct multi-file Python reference
// implementation, a markdown spec, and a short problem title for the given
// seed. The returned artifact must also pass the LLM-based public-API
// consistency gate; execution correctness is still verified later in the QA
// harness. Duplicate avoidance and non-Python languages are not yet
// supported; seed carries no such input.
//
// Preconditions:
// - model must be a language model reachable via GenerateStructured.
//
// Constraints:
//   - Returned files always include at least one problems.RoleSource file
//     and exactly one problems.RoleSpec file, with no duplicate paths.
//   - Title is non-empty.
//
// Side effects:
// - None. Files are returned in memory only; nothing is persisted.
//
// Signals:
//   - Model never produces a valid shape within maxShapeRetries attempts →
//     error.
//   - Model produces a shape-valid but inconsistent artifact for
//     maxConsistencyRetries attempts → error containing the final mismatches.
//   - Any error from generation.GenerateStructured (decode exhaustion,
//     invalid API key, provider error, cancelled context) is returned as-is.
func GenerateReference(ctx context.Context, model provider.LanguageModel, seed generation.SeedParams) (ReferenceResult, error) {
	basePrompt := buildPrompt(seed)
	currentPrompt := basePrompt
	var lastConsistencyResult ConsistencyResult

	for consistencyAttempt := 1; consistencyAttempt <= maxConsistencyRetries; consistencyAttempt++ {
		result, err := generateReferenceWithShapeRetries(ctx, model, currentPrompt, seed)
		if err != nil {
			return ReferenceResult{}, err
		}

		consistency, err := CheckSpecCodeConsistency(ctx, model, result.Files)
		if err != nil {
			return ReferenceResult{}, fmt.Errorf("agents: spec-code consistency check failed on attempt %d: %w", consistencyAttempt, err)
		}
		if consistency.Passed {
			return result, nil
		}

		lastConsistencyResult = consistency
		logging.FromContext(ctx).Warn("agents: reference implementation failed spec-code consistency check",
			zap.Int("attempt", consistencyAttempt),
			zap.Int("max_attempts", maxConsistencyRetries),
			zap.Strings("mismatches", consistency.Mismatches),
		)
		currentPrompt = consistencyRepairPrompt(basePrompt, result.Files, consistency.Mismatches)
	}

	return ReferenceResult{}, fmt.Errorf(
		"agents: gave up producing a spec-code consistent reference implementation after %d attempts: %s",
		maxConsistencyRetries,
		strings.Join(lastConsistencyResult.Mismatches, "; "),
	)
}

func generateReferenceWithShapeRetries(ctx context.Context, model provider.LanguageModel, prompt string, seed generation.SeedParams) (ReferenceResult, error) {
	basePrompt := prompt
	currentPrompt := prompt
	tracing := langfuse.WithTracing(
		langfuse.TraceName(referenceAgentTraceName),
		langfuse.SessionID(logging.CorrelationID(ctx)),
		langfuse.Metadata(map[string]any{
			"domain":     string(seed.Domain),
			"task_types": string(seed.TaskTypes),
			"difficulty": string(seed.Difficulty),
		}),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			logging.FromContext(ctx).Error("langfuse: flush error", zap.Error(err))
		}),
	)

	system := goai.WithSystem(referenceAgentSystemPrompt)
	effort := goai.WithProviderOptions(map[string]any{
		"reasoning_effort": generation.ReasoningEffortForDifficulty(seed.Difficulty),
	})

	for attempt := 1; attempt <= maxShapeRetries; attempt++ {
		result, err := generation.GenerateStructured[referenceOutput](ctx, model, currentPrompt, system, tracing, effort)
		if err != nil {
			return ReferenceResult{}, err
		}

		if shapeErr := validateShape(result.Files, result.Title); shapeErr != nil {
			logging.FromContext(ctx).Warn("agents: reference implementation response failed shape validation",
				zap.Int("attempt", attempt),
				zap.Int("max_attempts", maxShapeRetries),
				zap.Error(shapeErr),
			)
			currentPrompt = repairPrompt(basePrompt, shapeErr)
			continue
		}

		return ReferenceResult{Title: strings.TrimSpace(result.Title), Files: result.Files}, nil
	}

	return ReferenceResult{}, fmt.Errorf("agents: gave up producing a valid reference implementation after %d attempts", maxShapeRetries)
}

// buildPrompt describes the seed-specific task: domain, task-type
// combination, and difficulty. Output-format rules and the agent's role
// live in referenceAgentSystemPrompt instead, since they're identical on
// every call. V1 is Python-only, so the language is hardcoded rather than
// taken from seed.
func buildPrompt(seed generation.SeedParams) string {
	return fmt.Sprintf(
		"Generate a Python reference implementation for a %s-domain coding problem exercising %s, "+
			"at %s difficulty.\n\n%s",
		seed.Domain, seed.TaskTypes, seed.Difficulty, complexityGuidance(seed.Difficulty),
	)
}

// complexityGuidance translates a difficulty tier into concrete scale
// constraints for the reference implementation's own codebase — file count,
// class count, method count, and cross-file dependency depth. Kept local to
// this file rather than shared with transform.go: what "hard" means for the
// codebase's own scale is a different question from what it means for how
// well-hidden a transform's defect or gap is.
func complexityGuidance(difficulty generation.Difficulty) string {
	switch difficulty {
	case generation.DifficultyEasy:
		return "Keep the codebase small: a single file, at most one class (or a small set of free functions), " +
			"and no more than 3-4 public methods total. No dependencies between files."
	case generation.DifficultyMedium:
		return "Give the codebase moderate scale: 2-3 files, at least one class whose behavior depends on " +
			"another class or a shared data model, and 4-6 public methods total."
	case generation.DifficultyHard:
		return "Give the codebase real scale: at least 3 files, multiple classes with cross-file dependencies " +
			"(one class's correctness depends on state or behavior defined in another file), 6 or more public " +
			"methods total, and at least one invariant or piece of state that must stay consistent across more " +
			"than one method or class."
	default:
		return ""
	}
}

// maxTitleLength bounds the title the model may return. Problem titles are
// short labels ("Rate Limiter Token Bucket"), not descriptions — this catches
// a model that ignores the prompt and writes a sentence instead.
const maxTitleLength = 100

// validateShape checks structural rules that a schema-valid response can
// still violate: at least one source file, exactly one spec file, no
// duplicate paths, and a non-empty, reasonably short title.
func validateShape(files []problems.ProblemFile, title string) error {
	seenPaths := make(map[string]bool, len(files))
	sourceCount := 0
	specCount := 0

	for _, f := range files {
		if seenPaths[f.Path] {
			return fmt.Errorf("duplicate file path %q", f.Path)
		}
		seenPaths[f.Path] = true

		switch f.Role {
		case problems.RoleSource:
			sourceCount++
		case problems.RoleSpec:
			specCount++
		}
	}

	if sourceCount == 0 {
		return fmt.Errorf("expected at least one file with role %q, got none", problems.RoleSource)
	}
	if specCount != 1 {
		return fmt.Errorf("expected exactly one file with role %q, got %d", problems.RoleSpec, specCount)
	}
	if trimmed := strings.TrimSpace(title); trimmed == "" {
		return fmt.Errorf("expected a non-empty title, got none")
	} else if len(trimmed) > maxTitleLength {
		return fmt.Errorf("expected a title of at most %d characters, got %d", maxTitleLength, len(trimmed))
	}

	return nil
}

// repairPrompt asks the model to correct a response that decoded
// successfully but failed this agent's shape rules.
func repairPrompt(originalPrompt string, shapeErr error) string {
	return fmt.Sprintf(
		"%s\n\nYour previous response did not satisfy the required shape: %s\n"+
			"Respond again with a file list that satisfies all the rules above.",
		originalPrompt, shapeErr.Error(),
	)
}

// consistencyRepairPrompt asks the model to correct a reference artifact
// that failed the spec-code consistency check. It includes the failing
// artifact itself (not just the mismatch descriptions) so the model can see
// exactly what it wrote instead of regenerating from scratch and risking the
// same mismatch again.
func consistencyRepairPrompt(originalPrompt string, files []problems.ProblemFile, mismatches []string) string {
	var sb strings.Builder
	sb.WriteString(originalPrompt)
	sb.WriteString("\n\nThe previous reference artifact failed the spec-code consistency check for these reasons:\n- ")
	sb.WriteString(strings.Join(mismatches, "\n- "))
	sb.WriteString("\n\nHere is the previous attempt, which you must correct:\n\n")
	for _, f := range files {
		fmt.Fprintf(&sb, "<file path=%q role=%q>\n%s\n</file>\n", f.Path, f.Role, f.Content)
	}
	sb.WriteString("\nGenerate a corrected reference implementation whose public signatures match the spec exactly.")
	return sb.String()
}
