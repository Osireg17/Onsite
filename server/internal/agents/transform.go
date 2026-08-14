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

// transformAgentTraceName identifies this agent's traces in Langfuse.
const transformAgentTraceName = "transform-agent"

//go:embed prompts/transform.md
var transformAgentSystemPrompt string

// maxTransformShapeRetries bounds how many times we feed a structurally
// invalid transform response — including a model self-report that it
// couldn't cleanly apply the requested task-type combination — back to the
// model before giving up. Kept separate from the other agents' retry budgets
// so they can be tuned independently.
const maxTransformShapeRetries = 3

// transformOutput is the schema GenerateStructured decodes the model's
// response into. Sufficient mirrors consistencyOutput's self-report pattern:
// the model grades its own ability to satisfy the shape rules, since this
// codebase has no Python AST parser to verify function counts structurally.
// ChangedMethods is the same self-report pattern applied to which functions
// were touched, so the QA harness can later verify starter code fails the
// right tests without diffing or parsing Python itself.
type transformOutput struct {
	Sufficient     bool                   `json:"sufficient"`
	Files          []problems.ProblemFile `json:"files"`
	ChangedMethods []string               `json:"changed_methods"`
}

// TransformResult is GenerateTransform's return value: the full file set
// (reference files plus new starter counterparts) alongside the name of
// every function the transform touched.
type TransformResult struct {
	Files          []problems.ProblemFile
	ChangedMethods []string
}

// GenerateTransform produces candidate-facing starter code from a reference
// implementation: for each part of taskTypes, one distinct function is
// stripped to a stub, given a subtle bug, or removed entirely, per the
// spec's documented rules. Every other file and function is carried through
// unchanged.
//
// Preconditions:
//   - files is the output of GenerateReference: at least one problems.RoleSource
//     file and exactly one problems.RoleSpec file.
//
// Constraints:
//   - Returned Files are files with a new problems.RoleStarter counterpart
//     appended for every problems.RoleSource file — content identical to the
//     source for untouched files, transformed for the targeted ones.
//   - Returned ChangedMethods has exactly one entry per part of taskTypes,
//     naming the function that part's treatment was applied to.
//
// Side effects:
//   - None. Files are returned in memory only; nothing is persisted.
//
// Signals:
//   - files has no spec file or no source file → error.
//   - The reference implementation doesn't have enough distinct functions to
//     cleanly apply every part of taskTypes, or the model otherwise never
//     produces a valid shape, within maxTransformShapeRetries attempts →
//     error.
//   - Any error from generation.GenerateStructured (decode exhaustion,
//     invalid API key, provider error, cancelled context) is returned as-is.
func GenerateTransform(ctx context.Context, model provider.LanguageModel, files []problems.ProblemFile, taskTypes generation.TaskTypes) (TransformResult, error) {
	basePrompt, sourcePaths, err := buildTransformPrompt(files, taskTypes)
	if err != nil {
		return TransformResult{}, err
	}
	currentPrompt := basePrompt

	tracing := langfuse.WithTracing(
		langfuse.TraceName(transformAgentTraceName),
		langfuse.Metadata(map[string]any{
			"task_types": string(taskTypes),
		}),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			zap.L().Error("langfuse: flush error", zap.Error(err))
		}),
	)

	system := goai.WithSystem(transformAgentSystemPrompt)

	for attempt := 1; attempt <= maxTransformShapeRetries; attempt++ {
		result, err := generation.GenerateStructured[transformOutput](ctx, model, currentPrompt, system, tracing)
		if err != nil {
			return TransformResult{}, err
		}

		if shapeErr := validateTransformShape(result, sourcePaths, taskTypes); shapeErr != nil {
			zap.L().Warn("agents: transform response failed shape validation",
				zap.Int("attempt", attempt),
				zap.Int("max_attempts", maxTransformShapeRetries),
				zap.Error(shapeErr),
			)
			currentPrompt = repairPrompt(basePrompt, shapeErr)
			continue
		}

		return TransformResult{
			Files:          append(files, result.Files...),
			ChangedMethods: result.ChangedMethods,
		}, nil
	}

	return TransformResult{}, fmt.Errorf("agents: gave up producing a valid transform after %d attempts", maxTransformShapeRetries)
}

// buildTransformPrompt describes the reference implementation to transform
// and the task-type combination it must exercise. Unlike buildTestSuitePrompt,
// source file content is included — the model needs to see the actual
// implementation to strip, bug-inject, or remove a function from it. It also
// returns the source file paths so the caller can validate the response's
// shape against them.
func buildTransformPrompt(files []problems.ProblemFile, taskTypes generation.TaskTypes) (string, []string, error) {
	var spec string
	var sources []problems.ProblemFile

	for _, file := range files {
		switch file.Role {
		case problems.RoleSpec:
			if spec != "" {
				return "", nil, fmt.Errorf("agents: expected exactly one spec file")
			}
			spec = file.Content
		case problems.RoleSource:
			sources = append(sources, file)
		}
	}

	if spec == "" {
		return "", nil, fmt.Errorf("agents: transform generation requires a spec file")
	}
	if len(sources) == 0 {
		return "", nil, fmt.Errorf("agents: transform generation requires at least one source file")
	}

	sourcePaths := make([]string, len(sources))
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "Transform the following reference implementation to exercise these task types: %s.\n\n", taskTypes)
	prompt.WriteString("<spec>\n")
	prompt.WriteString(spec)
	prompt.WriteString("\n</spec>\n\n<source-files>\n")
	for i, file := range sources {
		sourcePaths[i] = file.Path
		fmt.Fprintf(&prompt, "<file path=%q>\n%s\n</file>\n", file.Path, file.Content)
	}
	prompt.WriteString("</source-files>")

	return prompt.String(), sourcePaths, nil
}

// validateTransformShape checks structural rules a schema-valid response can
// still violate: the model reported it could cleanly apply every part of the
// requested task-type combination, every returned file has role starter, the
// returned path set exactly matches the reference implementation's source
// file paths — one starter counterpart per source file, no more, no fewer,
// no duplicates — and changed_methods has exactly one distinct entry per
// part of taskTypes.
func validateTransformShape(result transformOutput, sourcePaths []string, taskTypes generation.TaskTypes) error {
	if !result.Sufficient {
		return fmt.Errorf("model reported the reference implementation does not have enough distinct functions to apply every part of the requested task-type combination")
	}

	expectedPaths := make(map[string]bool, len(sourcePaths))
	for _, p := range sourcePaths {
		expectedPaths[p] = true
	}

	seenPaths := make(map[string]bool, len(result.Files))
	for _, f := range result.Files {
		if f.Role != problems.RoleStarter {
			return fmt.Errorf("expected every file to have role %q, got %q for %q", problems.RoleStarter, f.Role, f.Path)
		}
		if !expectedPaths[f.Path] {
			return fmt.Errorf("file path %q does not match any reference implementation source file", f.Path)
		}
		if seenPaths[f.Path] {
			return fmt.Errorf("duplicate file path %q", f.Path)
		}
		seenPaths[f.Path] = true
	}

	if len(seenPaths) != len(expectedPaths) {
		return fmt.Errorf("expected a starter counterpart for all %d source files, got %d", len(expectedPaths), len(seenPaths))
	}

	expectedMethodCount := len(strings.Split(string(taskTypes), "+"))
	seenMethods := make(map[string]bool, len(result.ChangedMethods))
	for _, m := range result.ChangedMethods {
		if m == "" {
			return fmt.Errorf("changed_methods contains an empty method name")
		}
		if seenMethods[m] {
			return fmt.Errorf("changed_methods contains duplicate method name %q", m)
		}
		seenMethods[m] = true
	}
	if len(seenMethods) != expectedMethodCount {
		return fmt.Errorf("expected %d changed method(s) reported for task types %q, got %d", expectedMethodCount, taskTypes, len(seenMethods))
	}

	return nil
}
