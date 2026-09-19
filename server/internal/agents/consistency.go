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

const consistencyAgentTraceName = "spec-code-consistency-check"

//go:embed prompts/consistency.md
var consistencyAgentSystemPrompt string

// ConsistencyResult is the semantic result of comparing the public API in a
// generated source tree with the API documented by its Markdown spec.
type ConsistencyResult struct {
	Passed     bool
	Mismatches []string
}

type consistencyOutput struct {
	Passed     bool     `json:"passed"`
	Mismatches []string `json:"mismatches"`
}

// CheckSpecCodeConsistency asks the model to compare the Markdown spec with
// the generated Python source files. It does not execute code or repair an
// inconsistent artifact; the caller owns that retry policy.
//
// Future improvement: use Python AST extraction to provide authoritative
// normalized signatures to this comparison instead of relying on the model to
// read signatures directly from source text.
func CheckSpecCodeConsistency(ctx context.Context, model provider.LanguageModel, files []problems.ProblemFile) (ConsistencyResult, error) {
	prompt, err := buildConsistencyPrompt(files)
	if err != nil {
		return ConsistencyResult{}, err
	}

	tracing := langfuse.WithTracing(
		langfuse.TraceName(consistencyAgentTraceName),
		langfuse.SessionID(logging.CorrelationID(ctx)),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			logging.FromContext(ctx).Error("langfuse: flush error", zap.Error(err))
		}),
	)

	result, err := generation.GenerateStructured[consistencyOutput](
		ctx,
		model,
		prompt,
		goai.WithSystem(consistencyAgentSystemPrompt),
		tracing,
	)
	if err != nil {
		return ConsistencyResult{}, err
	}

	if result.Passed {
		result.Mismatches = nil
	} else if len(result.Mismatches) == 0 {
		result.Mismatches = []string{"model reported a spec/code inconsistency without describing any mismatch"}
	}

	return ConsistencyResult(result), nil
}

func buildConsistencyPrompt(files []problems.ProblemFile) (string, error) {
	var spec string
	var sources []problems.ProblemFile

	for _, file := range files {
		switch file.Role {
		case problems.RoleSpec:
			if spec != "" {
				return "", fmt.Errorf("agents: expected exactly one spec file")
			}
			spec = file.Content
		case problems.RoleSource:
			sources = append(sources, file)
		}
	}

	if spec == "" {
		return "", fmt.Errorf("agents: consistency check requires a spec file")
	}
	if len(sources) == 0 {
		return "", fmt.Errorf("agents: consistency check requires at least one source file")
	}

	var prompt strings.Builder
	prompt.WriteString("Compare the following Markdown spec against the generated Python source files.\n\n")
	prompt.WriteString("<spec>\n")
	prompt.WriteString(spec)
	prompt.WriteString("\n</spec>\n\n<source-files>\n")
	for _, file := range sources {
		fmt.Fprintf(&prompt, "<file path=%q>\n%s\n</file>\n", file.Path, file.Content)
	}
	prompt.WriteString("</source-files>")

	return prompt.String(), nil
}
