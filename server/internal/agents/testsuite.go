package agents

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/observability/langfuse"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

// testSuiteAgentTraceName identifies this agent's traces in Langfuse.
const testSuiteAgentTraceName = "test-suite-agent"

//go:embed prompts/testsuite.md
var testSuiteAgentSystemPrompt string

// maxTestShapeRetries bounds how many times we feed a structurally invalid
// test-suite response back to the model before giving up. Kept separate from
// maxShapeRetries so the two agents' retry budgets can be tuned independently.
const maxTestShapeRetries = 3

// topLevelTestDefinition finds the test functions the sandbox runner is
// designed to execute. The test-suite prompt requires this exact, simple
// shape, so checking it here lets an incomplete method_tests response be
// repaired before the slower QA harness runs.
var topLevelTestDefinition = regexp.MustCompile(`(?m)^def[ \t]+(test_[A-Za-z_][A-Za-z0-9_]*)[ \t]*\(`)

// testSuiteOutput is the schema GenerateStructured decodes the model's
// response into. MethodTests is a self-report, the same pattern as
// transformOutput's ChangedMethods: one entry per spec-documented function,
// mapping it to the "path::test_name" identifiers of every test that
// exercises it, so the QA harness can later verify starter code fails the
// right tests without parsing Python itself.
type testSuiteOutput struct {
	Files       []problems.ProblemFile `json:"files"`
	MethodTests map[string][]string    `json:"method_tests"`
}

// TestSuiteResult is GenerateTestSuite's return value: the full file set
// (input files plus new test files) alongside the method-to-tests mapping.
type TestSuiteResult struct {
	Files       []problems.ProblemFile
	MethodTests map[string][]string
}

// GenerateTestSuite writes a read-only Python test suite against the spec in
// files, without reading the reference implementation's own source content —
// only its file paths, so tests can import correctly without overfitting to
// implementation details the spec never promised. changedMethods (the
// transform agent's self-reported ChangedMethods, may be empty) is passed
// through as bare names only — never code, a diff, or the nature of the
// change — so this agent can invest extra edge-case coverage in those
// methods while remaining unable to see what, if anything, is wrong with
// them.
//
// Preconditions:
//   - files is the output of GenerateReference: at least one problems.RoleSource
//     file and exactly one problems.RoleSpec file.
//
// Constraints:
//   - Returned Files are files with a new problems.RoleTest file (or files)
//     appended, at least one, whose paths do not collide with any path in files.
//   - Returned MethodTests maps every test identifier's file path to one of
//     the new test files, in "path::test_name" form.
//
// Side effects:
//   - None. Files are returned in memory only; nothing is persisted.
//
// Signals:
//   - files has no spec file or no source file → error.
//   - Model never produces a valid shape within maxTestShapeRetries attempts →
//     error.
//   - Any error from generation.GenerateStructured (decode exhaustion,
//     invalid API key, provider error, cancelled context) is returned as-is.
func GenerateTestSuite(ctx context.Context, model provider.LanguageModel, files []problems.ProblemFile, changedMethods []string) (TestSuiteResult, error) {
	basePrompt, err := buildTestSuitePrompt(files, changedMethods)
	if err != nil {
		return TestSuiteResult{}, err
	}
	currentPrompt := basePrompt

	tracing := langfuse.WithTracing(
		langfuse.TraceName(testSuiteAgentTraceName),
		langfuse.SessionID(logging.CorrelationID(ctx)),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			logging.FromContext(ctx).Error("langfuse: flush error", zap.Error(err))
		}),
	)

	system := goai.WithSystem(testSuiteAgentSystemPrompt)
	// No Difficulty is threaded into this stage (see buildTestSuitePrompt) —
	// test-suite coverage must be complete regardless of tier, so effort is
	// pinned high rather than scaled down for easy problems.
	effort := goai.WithProviderOptions(map[string]any{"reasoning_effort": "high"})

	for attempt := 1; attempt <= maxTestShapeRetries; attempt++ {
		result, err := generation.GenerateStructured[testSuiteOutput](ctx, model, currentPrompt, system, tracing, effort)
		if err != nil {
			return TestSuiteResult{}, err
		}

		if shapeErr := validateTestShape(result, files); shapeErr != nil {
			logging.FromContext(ctx).Warn("agents: test suite response failed shape validation",
				zap.Int("attempt", attempt),
				zap.Int("max_attempts", maxTestShapeRetries),
				zap.Error(shapeErr),
			)
			currentPrompt = repairPrompt(basePrompt, shapeErr)
			continue
		}

		return TestSuiteResult{
			Files:       append(files, result.Files...),
			MethodTests: result.MethodTests,
		}, nil
	}

	return TestSuiteResult{}, fmt.Errorf("agents: gave up producing a valid test suite after %d attempts", maxTestShapeRetries)
}

// buildTestSuitePrompt describes the spec-under-test and the paths of the
// files that implement it. Source file content is deliberately omitted —
// only files' paths are included, so the model can write correct imports
// without reading (and overfitting to) the implementation itself.
// changedMethods, when non-empty, is appended as a bare name list only — see
// GenerateTestSuite's doc comment for why nothing else about them is shared.
func buildTestSuitePrompt(files []problems.ProblemFile, changedMethods []string) (string, error) {
	var spec string
	var sourcePaths []string

	for _, file := range files {
		switch file.Role {
		case problems.RoleSpec:
			if spec != "" {
				return "", fmt.Errorf("agents: expected exactly one spec file")
			}
			spec = file.Content
		case problems.RoleSource:
			sourcePaths = append(sourcePaths, file.Path)
		}
	}

	if spec == "" {
		return "", fmt.Errorf("agents: test-suite generation requires a spec file")
	}
	if len(sourcePaths) == 0 {
		return "", fmt.Errorf("agents: test-suite generation requires at least one source file")
	}

	var prompt strings.Builder
	prompt.WriteString("Write a Python test suite against the following Markdown spec.\n\n")
	prompt.WriteString("<spec>\n")
	prompt.WriteString(spec)
	prompt.WriteString("\n</spec>\n\n<source-file-paths>\n")
	for _, path := range sourcePaths {
		fmt.Fprintf(&prompt, "%s\n", path)
	}
	prompt.WriteString("</source-file-paths>")
	if len(changedMethods) > 0 {
		prompt.WriteString("\n\n<extra-coverage-methods>\n")
		for _, method := range changedMethods {
			fmt.Fprintf(&prompt, "%s\n", method)
		}
		prompt.WriteString("</extra-coverage-methods>")
	}

	return prompt.String(), nil
}

// validateTestShape checks structural rules that a schema-valid response can
// still violate: at least one test file, no duplicate paths among the new
// files, no path collision with the existing files the test suite was
// generated against, and a method_tests mapping whose test identifiers all
// reference one of the new test files, and every generated top-level test
// function is represented by at least one mapping entry.
func validateTestShape(result testSuiteOutput, existingFiles []problems.ProblemFile) error {
	existingPaths := make(map[string]bool, len(existingFiles))
	for _, f := range existingFiles {
		existingPaths[f.Path] = true
	}

	seenPaths := make(map[string]bool, len(result.Files))

	for _, f := range result.Files {
		if f.Role != problems.RoleTest {
			return fmt.Errorf("expected every file to have role %q, got %q for %q", problems.RoleTest, f.Role, f.Path)
		}
		if existingPaths[f.Path] {
			return fmt.Errorf("file path %q collides with an existing file", f.Path)
		}
		if seenPaths[f.Path] {
			return fmt.Errorf("duplicate file path %q", f.Path)
		}
		seenPaths[f.Path] = true
	}

	if len(result.Files) == 0 {
		return fmt.Errorf("expected at least one file with role %q, got none", problems.RoleTest)
	}

	if len(result.MethodTests) == 0 {
		return fmt.Errorf("expected method_tests to map at least one method to its tests, got none")
	}

	mappedTestIDs := make(map[string]bool)
	for method, testIDs := range result.MethodTests {
		if method == "" {
			return fmt.Errorf("method_tests contains an empty method name")
		}
		if len(testIDs) == 0 {
			return fmt.Errorf("method_tests entry for %q lists no tests", method)
		}
		for _, testID := range testIDs {
			path, name, found := strings.Cut(testID, "::")
			if !found || name == "" {
				return fmt.Errorf("method_tests entry for %q has malformed test identifier %q, expected \"path::test_name\"", method, testID)
			}
			if !seenPaths[path] {
				return fmt.Errorf("method_tests entry for %q references %q, which is not one of the returned test files", method, testID)
			}
			mappedTestIDs[testID] = true
		}
	}

	actualTestIDs := topLevelTestIDs(result.Files)
	for testID := range actualTestIDs {
		if !mappedTestIDs[testID] {
			return fmt.Errorf("method_tests does not cover generated test %q", testID)
		}
	}
	for testID := range mappedTestIDs {
		if !actualTestIDs[testID] {
			return fmt.Errorf("method_tests references generated test %q, but no matching top-level test function exists", testID)
		}
	}

	return nil
}

// topLevelTestIDs returns the identifiers emitted by testRunnerScript for
// prompt-conforming test files. Keeping this small parser at the generation
// boundary avoids accepting a model's self-reported mapping without checking
// it against the files it just returned.
func topLevelTestIDs(files []problems.ProblemFile) map[string]bool {
	ids := make(map[string]bool)
	for _, file := range files {
		for _, match := range topLevelTestDefinition.FindAllStringSubmatch(file.Content, -1) {
			ids[file.Path+"::"+match[1]] = true
		}
	}
	return ids
}
