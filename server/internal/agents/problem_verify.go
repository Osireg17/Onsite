package agents

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/qa"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/observability/langfuse"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

const problemVerifyAgentTraceName = "problem-statement-verifier"

//go:embed prompts/problem_verify.md
var problemVerifyAgentSystemPrompt string

// ProblemVerification is the verifier's verdict on a problem statement.
// Mismatches is empty when Passed is true.
type ProblemVerification struct {
	Passed     bool
	Mismatches []string
}

type problemVerifyOutput struct {
	Passed     bool     `json:"passed"`
	Mismatches []string `json:"mismatches"`
}

// VerifyProblemStatement checks a problem statement against what the starter
// code really does: the tests it fails, with their tracebacks. It exists
// because the statement is written by a model that never ran the starter, so
// nothing else stops it from describing the wrong function, inventing a
// symptom, or giving the fix away.
//
// Preconditions:
//   - files holds exactly one problems.RoleSpec file and at least one
//     problems.RoleStarter file.
//   - failures is the qa.Result.StarterFailures of a passing harness run.
//
// Side effects:
//   - None. Reports a verdict only; the caller owns the retry policy.
//
// Signals:
//   - files has no spec file, more than one, or no starter file → error.
//   - changedMethods or failures is empty → error: with no evidence there is
//     nothing to verify against.
//   - A failed verdict is a ProblemVerification, not an error. If the model
//     fails without saying why, a default mismatch is supplied so the caller
//     always has feedback to hand back to the writer.
//   - Any error from generation.GenerateStructured is returned as-is.
func VerifyProblemStatement(ctx context.Context, model provider.LanguageModel, files []problems.ProblemFile, statement string, changedMethods []string, failures []qa.StarterFailure) (ProblemVerification, error) {
	prompt, err := buildProblemVerifyPrompt(files, statement, changedMethods, failures)
	if err != nil {
		return ProblemVerification{}, err
	}

	tracing := langfuse.WithTracing(
		langfuse.TraceName(problemVerifyAgentTraceName),
		langfuse.SessionID(logging.CorrelationID(ctx)),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			logging.FromContext(ctx).Error("langfuse: flush error", zap.Error(err))
		}),
	)

	result, err := generation.GenerateStructured[problemVerifyOutput](
		ctx,
		model,
		prompt,
		goai.WithSystem(problemVerifyAgentSystemPrompt),
		tracing,
	)
	if err != nil {
		return ProblemVerification{}, err
	}

	if result.Passed {
		result.Mismatches = nil
	} else if len(result.Mismatches) == 0 {
		result.Mismatches = []string{"verifier rejected the statement without describing any problem"}
	}

	return ProblemVerification(result), nil
}

func buildProblemVerifyPrompt(files []problems.ProblemFile, statement string, changedMethods []string, failures []qa.StarterFailure) (string, error) {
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
		return "", fmt.Errorf("agents: problem statement verification requires a spec file")
	}
	if len(starters) == 0 {
		return "", fmt.Errorf("agents: problem statement verification requires at least one starter file")
	}
	if len(changedMethods) == 0 {
		return "", fmt.Errorf("agents: problem statement verification requires at least one changed method")
	}
	if len(failures) == 0 {
		return "", fmt.Errorf("agents: problem statement verification requires the starter's test failures")
	}

	// Every value below comes from a model, a test run, or a generated file,
	// so none of it is written raw: JSON-encoding escapes "<" and ">" (as
	// \u003c / \u003e), which means no value can contain a closing tag and end
	// its own data region early.
	var prompt strings.Builder
	prompt.WriteString("Review this problem statement. Each section holds JSON-encoded strings.\n\n<statement>\n")
	prompt.WriteString(untrusted(statement))
	prompt.WriteString("\n</statement>\n\n<changed-functions>\n")
	for _, method := range changedMethods {
		fmt.Fprintf(&prompt, "%s\n", untrusted(method))
	}
	prompt.WriteString("</changed-functions>\n\n<spec>\n")
	prompt.WriteString(untrusted(spec))
	prompt.WriteString("\n</spec>\n\n<starter-files>\n")
	for _, file := range starters {
		fmt.Fprintf(&prompt, "{\"path\": %s, \"content\": %s}\n", untrusted(file.Path), untrusted(file.Content))
	}
	prompt.WriteString("</starter-files>\n\n<starter-failures>\n")
	for _, failure := range failures {
		fmt.Fprintf(&prompt, "{\"test\": %s, \"functions\": %s, \"test_source\": %s, \"traceback\": %s}\n",
			untrusted(failure.TestID), untrusted(strings.Join(failure.Methods, ", ")),
			untrusted(failure.TestSource), untrusted(failure.Traceback))
	}
	prompt.WriteString("</starter-failures>")

	return prompt.String(), nil
}

// untrusted JSON-encodes s so it can sit inside a tagged prompt section
// without being able to close that section. json.Marshal escapes "<", ">" and
// "&" by default and cannot fail on a string.
func untrusted(s string) string {
	encoded, _ := json.Marshal(s)
	return string(encoded)
}
