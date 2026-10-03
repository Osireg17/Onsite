// Package qa implements the QA harness gate: verifying, by actually
// executing code through Judge0 rather than inspecting source, that a
// generated problem's reference solution passes its own test suite and its
// starter code fails exactly the tests tied to what the transform agent
// changed.
package qa

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

// Category classifies which pipeline stage a failed check implicates, so a
// caller can route corrective feedback to that stage without parsing
// Reasons' free text.
type Category string

const (
	// CategoryTestCoverage means the test suite contains a test that isn't
	// accounted for in its own method_tests mapping — a test-suite defect.
	CategoryTestCoverage Category = "test_coverage"
	// CategoryReferenceCrashed means the reference solution crashed before
	// one or more expected tests could run (e.g. a syntax error) — a
	// reference-implementation defect.
	CategoryReferenceCrashed Category = "reference_crashed"
	// CategoryReference means the reference solution ran but failed a test
	// it must pass — a reference-implementation defect.
	CategoryReference Category = "reference"
	// CategoryStarterCrashed means the starter code crashed before one or
	// more expected tests could run (e.g. a syntax error) — a transform
	// defect.
	CategoryStarterCrashed Category = "starter_crashed"
	// CategoryStarterOverFailed means the starter code failed a test outside
	// what the transform reported changing — a transform defect (an
	// undisclosed side effect).
	CategoryStarterOverFailed Category = "starter_over_failed"
	// CategoryStarterUnderFailed means the starter code passed every test
	// for a method the transform reported changing — a transform defect
	// (the injected change isn't a real, test-visible defect).
	CategoryStarterUnderFailed Category = "starter_under_failed"
	// CategoryProblemStatement means the candidate-facing problem statement
	// could not be made to match the starter's real failures within the
	// retry budget — a problem-statement-agent defect. Produced by the
	// pipeline, not by RunHarness itself.
	CategoryProblemStatement Category = "problem_statement"
)

// Result is the harness's verdict for one generated problem. Passed is the
// gate decision. Reasons explains every way it failed, empty when Passed is
// true. Categories is parallel to Reasons — Categories[i] classifies
// Reasons[i] — since a single Result can carry reasons from more than one
// check (see checkStarter). Diagnostics carries extra, cheaply-derived
// context for a CategoryReference/CategoryReferenceCrashed failure — see
// ReferenceFailureDiagnostic. StarterFailures is populated only when Passed
// is true: the tests the starter failed, with the evidence of how, so a later
// stage can check the problem statement against what a candidate will
// actually see.
type Result struct {
	Passed          bool
	Reasons         []string
	Categories      []Category
	Diagnostics     []ReferenceFailureDiagnostic `json:"diagnostics,omitempty"`
	StarterFailures []StarterFailure             `json:"starter_failures,omitempty"`
}

// StarterFailure is one test the starter code failed on a passing run: the
// observable symptom a candidate sees before fixing anything. Same shape as
// ReferenceFailureDiagnostic, built by the same helpers.
type StarterFailure ReferenceFailureDiagnostic

// ReferenceFailureDiagnostic is extra, cheaply-derived context attached to a
// CategoryReference or CategoryReferenceCrashed failure, to help judge later
// whether a rejected run reflects a genuine reference-implementation bug or
// a spec ambiguous enough that the reference and test-suite agents made
// different valid readings of it. Populated entirely from data the harness
// already has in hand — no additional LLM calls.
type ReferenceFailureDiagnostic struct {
	TestID     string   `json:"test_id"`
	Methods    []string `json:"methods"`
	TestSource string   `json:"test_source,omitempty"`
	Traceback  string   `json:"traceback,omitempty"`
}

// RunHarness executes the QA harness gate against files (the merged
// pipeline output: source, starter, spec, and test files), given the
// transform agent's self-reported changedMethods and the test-suite agent's
// self-reported methodTests mapping.
//
// Preconditions:
//   - Every name in changedMethods is a key in methodTests — callers must
//     verify this alignment before calling RunHarness; it is not re-checked
//     here.
//   - files contains at least one problems.RoleSource file, a matching
//     problems.RoleStarter counterpart for each (same Path), and at least
//     one problems.RoleTest file.
//
// Side effects:
//   - None beyond the Judge0 API calls RunHarness makes through client.
//
// Signals:
//   - Any failure building a submission or talking to Judge0 → wrapped error.
//   - A failed gate check (reference fails a test, starter crashes, starter
//     fails the wrong tests) is reported in the returned Result, not as an
//     error.
func RunHarness(ctx context.Context, client *judge0.Client, files []problems.ProblemFile, changedMethods []string, methodTests map[string][]string) (Result, error) {
	sources, starters, tests := splitFiles(files)

	allTestIDs := allTestIDsFrom(methodTests)

	referenceOutcomes, referenceStderr, err := runSuite(ctx, client, sources, tests)
	if err != nil {
		return Result{}, fmt.Errorf("qa: running reference solution: %w", err)
	}
	if result, failed := checkTestCoverage(referenceOutcomes, allTestIDs); failed {
		return result, nil
	}
	if result, failed := checkReference(referenceOutcomes, allTestIDs, methodTests, tests, referenceStderr); failed {
		return result, nil
	}

	starterOutcomes, starterStderr, err := runSuite(ctx, client, starters, tests)
	if err != nil {
		return Result{}, fmt.Errorf("qa: running starter code: %w", err)
	}
	result := checkStarter(starterOutcomes, allTestIDs, changedMethods, methodTests)
	if result.Passed {
		result.StarterFailures = starterFailures(starterOutcomes, allTestIDs, methodTests, tests, starterStderr)
	}
	return result, nil
}

// starterFailures builds one StarterFailure per test the starter failed, in
// allTestIDs order. Only called once checkStarter has confirmed the starter
// failed exactly the tests tied to what changed.
func starterFailures(outcomes map[string]bool, allTestIDs []string, methodTests map[string][]string, testFiles []problems.ProblemFile, stderr string) []StarterFailure {
	var failures []StarterFailure
	for _, id := range allTestIDs {
		if !outcomes[id] {
			failures = append(failures, StarterFailure(referenceFailureDiagnostic(id, methodTests, testFiles, stderr)))
		}
	}
	return failures
}

// checkTestCoverage verifies every test the runner actually discovered and
// executed is accounted for in methodTests. allTestIDs — and therefore every
// other check in this file — is derived solely from the test-suite agent's
// self-reported method_tests mapping; a real test file the agent omitted
// from that mapping would otherwise never be checked at all, letting the
// reference fail it or the starter fail it unexpectedly with the gate still
// passing.
func checkTestCoverage(outcomes map[string]bool, allTestIDs []string) (Result, bool) {
	expected := toSet(allTestIDs)
	var uncovered []string
	for id := range outcomes {
		if !expected[id] {
			uncovered = append(uncovered, id)
		}
	}
	if len(uncovered) > 0 {
		return Result{
			Passed:     false,
			Reasons:    []string{fmt.Sprintf("test suite contains %d test(s) not covered by method_tests: %s", len(uncovered), joinSorted(uncovered))},
			Categories: []Category{CategoryTestCoverage},
		}, true
	}
	return Result{}, false
}

// checkReference verifies the reference solution passed every expected
// test. A test id present in methodTests but absent from outcomes means the
// run crashed before that test could execute (e.g. a syntax error) rather
// than the test simply failing — these are reported as distinct failure
// reasons. Either failure attaches a ReferenceFailureDiagnostic per affected
// test, built entirely from methodTests, testFiles, and stderr — data this
// function already has in hand, so this costs no extra LLM or Judge0 calls.
func checkReference(outcomes map[string]bool, allTestIDs []string, methodTests map[string][]string, testFiles []problems.ProblemFile, stderr string) (Result, bool) {
	if missing := missingIDs(allTestIDs, outcomes); len(missing) > 0 {
		sort.Strings(missing)
		var diags []ReferenceFailureDiagnostic
		for _, id := range missing {
			diags = append(diags, referenceFailureDiagnostic(id, methodTests, testFiles, stderr))
		}
		return Result{
			Passed:      false,
			Reasons:     []string{fmt.Sprintf("reference solution crashed before %d expected test(s) could run: %s", len(missing), joinSorted(missing))},
			Categories:  []Category{CategoryReferenceCrashed},
			Diagnostics: diags,
		}, true
	}

	var failed []string
	for _, id := range allTestIDs {
		if !outcomes[id] {
			failed = append(failed, id)
		}
	}
	if len(failed) > 0 {
		sort.Strings(failed)
		var diags []ReferenceFailureDiagnostic
		for _, id := range failed {
			diags = append(diags, referenceFailureDiagnostic(id, methodTests, testFiles, stderr))
		}
		return Result{
			Passed:      false,
			Reasons:     []string{fmt.Sprintf("reference solution failed %d test(s) it must pass: %s", len(failed), joinSorted(failed))},
			Categories:  []Category{CategoryReference},
			Diagnostics: diags,
		}, true
	}

	return Result{}, false
}

// referenceFailureDiagnostic builds one test id's diagnostic entry: which
// spec-documented method(s) it's filed under, its own source (best-effort
// text slice, not a parser), and its exact traceback out of stderr's
// delimited blocks (see testRunnerScript in sandbox.go).
func referenceFailureDiagnostic(testID string, methodTests map[string][]string, testFiles []problems.ProblemFile, stderr string) ReferenceFailureDiagnostic {
	return ReferenceFailureDiagnostic{
		TestID:     testID,
		Methods:    methodsForTestID(testID, methodTests),
		TestSource: extractTestSource(testID, testFiles),
		Traceback:  stderrForTestID(testID, stderr),
	}
}

// methodsForTestID inverts methodTests to find every method key whose test
// list includes id.
func methodsForTestID(id string, methodTests map[string][]string) []string {
	var methods []string
	for method, ids := range methodTests {
		if slices.Contains(ids, id) {
			methods = append(methods, method)
		}
	}
	sort.Strings(methods)
	return methods
}

// topLevelDefinition finds the start of any top-level def/class, used by
// extractTestSource to find where a test function's body ends.
var topLevelDefinition = regexp.MustCompile(`(?m)^(def|class)[ \t]`)

// extractTestSource pulls a failing test function's own source out of
// testFiles by locating its "def <name>(...):" line and scanning forward to
// the next top-level definition or end of file. Best-effort text slicing,
// not a Python parser — good enough for a diagnostic, not a correctness
// check.
func extractTestSource(id string, testFiles []problems.ProblemFile) string {
	path, name, found := strings.Cut(id, "::")
	if !found {
		return ""
	}

	var content string
	for _, f := range testFiles {
		if f.Path == path {
			content = f.Content
			break
		}
	}
	if content == "" {
		return ""
	}

	def := regexp.MustCompile(`(?m)^def[ \t]+` + regexp.QuoteMeta(name) + `[ \t]*\(`)
	loc := def.FindStringIndex(content)
	if loc == nil {
		return ""
	}

	lineStart := strings.LastIndex(content[:loc[0]], "\n") + 1
	rest := content[loc[1]:]
	end := len(content)
	if m := topLevelDefinition.FindStringIndex(rest); m != nil {
		end = loc[1] + m[0]
	}

	return strings.TrimRight(content[lineStart:end], "\n")
}

// stderrForTestID pulls one test id's traceback out of a run's combined
// stderr by splitting on the "---TRACEBACK <marker>" delimiters
// testRunnerScript prints before each one (see sandbox.go). A test that
// failed after running has a "path::name" marker; a test missing because
// its whole module failed to import has only a "path" marker (the crash
// happens before any test in that module runs), so this falls back to that
// when the full id's marker isn't found. Returns "" if neither is present —
// e.g. a test the reference passed, or a Judge0 run from before this
// delimiter existed.
func stderrForTestID(id, stderr string) string {
	marker := "---TRACEBACK " + id
	idx := strings.Index(stderr, marker)
	if idx == -1 {
		if path, _, found := strings.Cut(id, "::"); found {
			marker = "---TRACEBACK " + path
			idx = strings.Index(stderr, marker)
		}
	}
	if idx == -1 {
		return ""
	}
	rest := stderr[idx+len(marker):]
	rest = strings.TrimPrefix(rest, "\n")
	if next := strings.Index(rest, "---TRACEBACK "); next != -1 {
		rest = rest[:next]
	}
	return strings.TrimRight(rest, "\n")
}

// checkStarter verifies the starter code failed nothing outside the changed
// methods' tests, and failed at least one test for every changed method — not
// necessarily all of them. A method can have several tests covering distinct
// documented behaviors, and a realistic subtle bug-fix defect often only
// breaks one of them (e.g. the invalid-transition case, not the valid-path
// case); requiring every one of a method's tests to fail would reject
// legitimate, narrowly-scoped defects. Distinguishes a crash (missing test
// ids) from a wrong set of failures (present but mismatched).
func checkStarter(outcomes map[string]bool, allTestIDs, changedMethods []string, methodTests map[string][]string) Result {
	if missing := missingIDs(allTestIDs, outcomes); len(missing) > 0 {
		return Result{
			Passed:     false,
			Reasons:    []string{fmt.Sprintf("starter code crashed before %d expected test(s) could run: %s", len(missing), joinSorted(missing))},
			Categories: []Category{CategoryStarterCrashed},
		}
	}

	expected := toSet(testIDsFor(changedMethods, methodTests))
	var actualFailing []string
	for _, id := range allTestIDs {
		if !outcomes[id] {
			actualFailing = append(actualFailing, id)
		}
	}
	actual := toSet(actualFailing)

	var overFailed []string
	for id := range actual {
		if !expected[id] {
			overFailed = append(overFailed, id)
		}
	}

	var underFailedMethods []string
	for _, method := range changedMethods {
		var anyFailed bool
		for _, id := range methodTests[method] {
			if actual[id] {
				anyFailed = true
				break
			}
		}
		if !anyFailed {
			underFailedMethods = append(underFailedMethods, method)
		}
	}

	var reasons []string
	var categories []Category
	if len(overFailed) > 0 {
		reasons = append(reasons, fmt.Sprintf("starter code failed %d unexpected test(s): %s", len(overFailed), joinSorted(overFailed)))
		categories = append(categories, CategoryStarterOverFailed)
	}
	if len(underFailedMethods) > 0 {
		sort.Strings(underFailedMethods)
		reasons = append(reasons, fmt.Sprintf("starter code should have failed at least one test for changed method(s) %s, but passed all of them", strings.Join(underFailedMethods, ", ")))
		categories = append(categories, CategoryStarterUnderFailed)
	}
	if len(reasons) > 0 {
		return Result{Passed: false, Reasons: reasons, Categories: categories}
	}

	return Result{Passed: true}
}

func splitFiles(files []problems.ProblemFile) (sources, starters, tests []problems.ProblemFile) {
	for _, f := range files {
		switch f.Role {
		case problems.RoleSource:
			sources = append(sources, f)
		case problems.RoleStarter:
			starters = append(starters, f)
		case problems.RoleTest:
			tests = append(tests, f)
		}
	}
	return sources, starters, tests
}

func allTestIDsFrom(methodTests map[string][]string) []string {
	set := make(map[string]bool)
	for _, ids := range methodTests {
		for _, id := range ids {
			set[id] = true
		}
	}
	return keys(set)
}

func testIDsFor(methods []string, methodTests map[string][]string) []string {
	set := make(map[string]bool)
	for _, m := range methods {
		for _, id := range methodTests[m] {
			set[id] = true
		}
	}
	return keys(set)
}

// missingIDs returns the entries of expected that have no corresponding key
// in actual at all — as opposed to being present but failed.
func missingIDs(expected []string, actual map[string]bool) []string {
	var missing []string
	for _, id := range expected {
		if _, ok := actual[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

func toSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func keys(set map[string]bool) []string {
	result := make([]string, 0, len(set))
	for k := range set {
		result = append(result, k)
	}
	sort.Strings(result)
	return result
}

func joinSorted(ids []string) string {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	return strings.Join(sorted, ", ")
}
