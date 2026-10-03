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

// problemAgentTraceName identifies this agent's traces in Langfuse.
const problemAgentTraceName = "problem-statement-agent"

// ProblemStatementPath is where the candidate-facing problem statement lives
// in a problem's file set. A fixed name, not model-chosen: the model only
// writes the content, so it can't collide with the spec's or a source file's
// path.
const ProblemStatementPath = "PROBLEM.md"

//go:embed prompts/problem.md
var problemAgentSystemPrompt string

// maxProblemShapeRetries bounds how many times we re-ask for a statement
// after the model returns an empty one. Kept separate from the other agents'
// retry budgets so they can be tuned independently.
const maxProblemShapeRetries = 3

type problemOutput struct {
	Statement string `json:"statement"`
}

// GenerateProblemStatement writes the candidate-facing problem statement for
// a transformed codebase: what it does, and what the candidate has to fix,
// finish, or add. Bug-fix tasks are described by observable symptom only —
// never the cause or the fix.
//
// The statement is deliberately a separate artifact from the spec. The spec
// documents the whole API and is written before the task exists; the
// statement can only be written once the transform has decided what to
// break.
//
// Preconditions:
//   - files is the output of GenerateTransform: exactly one problems.RoleSpec
//     file and at least one problems.RoleStarter file.
//   - changedMethods is the transform's changed_methods list.
//
// Constraints:
//   - feedback is empty on a first attempt. On a retry it holds the
//     verifier's reasons the previous statement was rejected, and is passed
//     to the model so it can correct them.
//   - The returned file has Path ProblemStatementPath and role
//     problems.RoleProblem, with non-blank content.
//
// Side effects:
//   - None. The file is returned in memory only; nothing is persisted.
//
// Signals:
//   - files has no spec file, more than one, or no starter file → error.
//   - changedMethods is empty → error.
//   - The model returns a blank statement on every one of
//     maxProblemShapeRetries attempts → error.
//   - Any error from generation.GenerateStructured is returned as-is.
func GenerateProblemStatement(ctx context.Context, model provider.LanguageModel, files []problems.ProblemFile, taskTypes generation.TaskTypes, changedMethods []string, feedback []string) (problems.ProblemFile, error) {
	basePrompt, err := buildProblemPrompt(files, taskTypes, changedMethods, feedback)
	if err != nil {
		return problems.ProblemFile{}, err
	}
	currentPrompt := basePrompt

	tracing := langfuse.WithTracing(
		langfuse.TraceName(problemAgentTraceName),
		langfuse.SessionID(logging.CorrelationID(ctx)),
		langfuse.Metadata(map[string]any{
			"task_types": string(taskTypes),
			"is_retry":   len(feedback) > 0,
		}),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			logging.FromContext(ctx).Error("langfuse: flush error", zap.Error(err))
		}),
	)

	system := goai.WithSystem(problemAgentSystemPrompt)

	for attempt := 1; attempt <= maxProblemShapeRetries; attempt++ {
		result, err := generation.GenerateStructured[problemOutput](ctx, model, currentPrompt, system, tracing)
		if err != nil {
			return problems.ProblemFile{}, err
		}

		statement := strings.TrimSpace(result.Statement)
		if statement == "" {
			logging.FromContext(ctx).Warn("agents: problem statement response was blank",
				zap.Int("attempt", attempt),
				zap.Int("max_attempts", maxProblemShapeRetries),
			)
			currentPrompt = repairPrompt(basePrompt, fmt.Errorf("statement was empty"))
			continue
		}

		return problems.ProblemFile{
			Path:    ProblemStatementPath,
			Content: statement,
			Role:    problems.RoleProblem,
		}, nil
	}

	return problems.ProblemFile{}, fmt.Errorf("agents: gave up producing a problem statement after %d attempts", maxProblemShapeRetries)
}

// buildProblemPrompt hands the model the spec, the starter code the
// candidate will actually receive, and the functions that were changed. Unlike
// the test-suite prompt, starter content is included — the model has to see
// whether each changed function is a stub, missing, or has a real body to
// pick the right treatment. Source (reference) files are deliberately left
// out: with the correct implementation in view, the model could describe the
// fix instead of the symptom.
func buildProblemPrompt(files []problems.ProblemFile, taskTypes generation.TaskTypes, changedMethods []string, feedback []string) (string, error) {
	var spec string
	var starters []problems.ProblemFile

	for _, file := range files {
		switch file.Role {
		case problems.RoleSpec:
			if spec != "" {
				return "", fmt.Errorf("agents: expected exactly one spec file")
			}
			spec = file.Content
		case problems.RoleStarter:
			starters = append(starters, file)
		}
	}

	if spec == "" {
		return "", fmt.Errorf("agents: problem statement generation requires a spec file")
	}
	if len(starters) == 0 {
		return "", fmt.Errorf("agents: problem statement generation requires at least one starter file")
	}
	if len(changedMethods) == 0 {
		return "", fmt.Errorf("agents: problem statement generation requires at least one changed method")
	}

	var prompt strings.Builder
	fmt.Fprintf(&prompt, "Write the problem statement for a task with these task types: %s.\n\n", taskTypes)
	prompt.WriteString("<changed-functions>\n")
	for _, method := range changedMethods {
		fmt.Fprintf(&prompt, "%s\n", method)
	}
	prompt.WriteString("</changed-functions>\n\n<spec>\n")
	prompt.WriteString(spec)
	prompt.WriteString("\n</spec>\n\n<starter-files>\n")
	for _, file := range starters {
		fmt.Fprintf(&prompt, "<file path=%q>\n%s\n</file>\n", file.Path, file.Content)
	}
	prompt.WriteString("</starter-files>")

	if len(feedback) > 0 {
		prompt.WriteString("\n\n<reviewer-feedback>\nYour previous statement was rejected for these reasons:\n")
		for _, reason := range feedback {
			fmt.Fprintf(&prompt, "- %s\n", reason)
		}
		prompt.WriteString("</reviewer-feedback>")
	}

	return prompt.String(), nil
}
