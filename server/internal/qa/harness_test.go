package qa

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

var harnessFiles = []problems.ProblemFile{
	{Path: "main.py", Content: "def add(a, b):\n    return a + b\n\ndef sub(a, b):\n    return a - b\n", Role: problems.RoleSource},
	{Path: "main.py", Content: "def add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n", Role: problems.RoleStarter},
	{Path: "test_main.py", Content: "from main import add, sub\n", Role: problems.RoleTest},
}

var harnessMethodTests = map[string][]string{
	"add": {"test_main.py::test_add"},
	"sub": {"test_main.py::test_sub"},
}

const passingOutput = "PASS test_main.py::test_add\nPASS test_main.py::test_sub\n"

const failingAddOutput = "FAIL test_main.py::test_add\nPASS test_main.py::test_sub\n"

const failingSubOutput = "PASS test_main.py::test_add\nFAIL test_main.py::test_sub\n"

const bothFailOutput = "FAIL test_main.py::test_add\nFAIL test_main.py::test_sub\n"

// newFakeJudge0 returns a Client backed by an httptest server that answers
// every submission immediately (status Accepted) with the given stdout
// values in order, one per Run call.
func newFakeJudge0(t *testing.T, stdouts []string) *judge0.Client {
	t.Helper()
	var call int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
			return
		}

		stdout := ""
		if call < len(stdouts) {
			stdout = stdouts[call]
		}
		call++

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{"id": 3, "description": "Accepted"},
			"stdout": base64.StdEncoding.EncodeToString([]byte(stdout)),
		})
	}))
	t.Cleanup(server.Close)

	return judge0.NewClient(server.URL, "test-key")
}

func newFailingJudge0(t *testing.T, statusCode int) *judge0.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
	}))
	t.Cleanup(server.Close)
	return judge0.NewClient(server.URL, "test-key")
}

func TestRunHarness_PassesWhenReferencePassesAndStarterFailsExactlyChangedMethod(t *testing.T) {
	client := newFakeJudge0(t, []string{passingOutput, failingAddOutput})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !result.Passed {
		t.Fatalf("expected gate to pass, got Reasons: %v", result.Reasons)
	}
}

func TestRunHarness_FailsWhenReferenceFailsATest(t *testing.T) {
	client := newFakeJudge0(t, []string{failingAddOutput})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if !containsSubstring(result.Reasons, "reference solution failed") {
		t.Fatalf("expected a reference-failure reason, got %v", result.Reasons)
	}
	if !containsCategory(result.Categories, CategoryReference) {
		t.Fatalf("expected CategoryReference, got %v", result.Categories)
	}
}

func TestRunHarness_FailsWhenReferenceCrashes(t *testing.T) {
	client := newFakeJudge0(t, []string{"Traceback (most recent call last):\n  ImportError: no module named main\n"})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if !containsSubstring(result.Reasons, "reference solution crashed") {
		t.Fatalf("expected a reference-crash reason, got %v", result.Reasons)
	}
	if !containsCategory(result.Categories, CategoryReferenceCrashed) {
		t.Fatalf("expected CategoryReferenceCrashed, got %v", result.Categories)
	}
}

func TestRunHarness_FailsOnUnexpectedStarterFailure(t *testing.T) {
	// Reference passes; starter fails both tests, but only "add" was changed
	// — "sub" failing too is an over-fail.
	client := newFakeJudge0(t, []string{passingOutput, bothFailOutput})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if !containsSubstring(result.Reasons, "unexpected test") {
		t.Fatalf("expected an over-fail reason, got %v", result.Reasons)
	}
	if !containsCategory(result.Categories, CategoryStarterOverFailed) {
		t.Fatalf("expected CategoryStarterOverFailed, got %v", result.Categories)
	}
}

func TestRunHarness_FailsWhenStarterDoesNotFailExpectedTest(t *testing.T) {
	// Reference passes; starter passes both tests, but "add" was supposed to
	// fail — an under-fail.
	client := newFakeJudge0(t, []string{passingOutput, passingOutput})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if !containsSubstring(result.Reasons, "should have failed") {
		t.Fatalf("expected an under-fail reason, got %v", result.Reasons)
	}
	if !containsCategory(result.Categories, CategoryStarterUnderFailed) {
		t.Fatalf("expected CategoryStarterUnderFailed, got %v", result.Categories)
	}
}

func TestRunHarness_ReportsBothCategoriesWhenStarterOverAndUnderFails(t *testing.T) {
	// "add" was changed but the starter passes it anyway (under-fail), while
	// "sub" (untouched) fails unexpectedly (over-fail) — both in one Result.
	client := newFakeJudge0(t, []string{passingOutput, failingSubOutput})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if len(result.Reasons) != 2 || len(result.Categories) != 2 {
		t.Fatalf("expected 2 reasons and 2 categories, got Reasons: %v, Categories: %v", result.Reasons, result.Categories)
	}
	if !containsCategory(result.Categories, CategoryStarterOverFailed) {
		t.Fatalf("expected CategoryStarterOverFailed, got %v", result.Categories)
	}
	if !containsCategory(result.Categories, CategoryStarterUnderFailed) {
		t.Fatalf("expected CategoryStarterUnderFailed, got %v", result.Categories)
	}
}

func TestRunHarness_PassesWhenAtLeastOneTestFailsPerChangedMethod(t *testing.T) {
	// "add" has two tests covering different behaviors. A narrowly-scoped
	// defect (the kind a real subtle bug-fix produces) only breaks one of
	// them — the gate should still pass, since every changed method just
	// needs at least one of its tests to fail, not all of them.
	files := []problems.ProblemFile{
		{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
		{Path: "main.py", Content: "def add(a, b):\n    return a + b if a >= 0 else a - b\n", Role: problems.RoleStarter},
		{Path: "test_main.py", Content: "from main import add\n", Role: problems.RoleTest},
	}
	methodTests := map[string][]string{
		"add": {"test_main.py::test_add_positive", "test_main.py::test_add_negative"},
	}
	referenceOutput := "PASS test_main.py::test_add_positive\nPASS test_main.py::test_add_negative\n"
	starterOutput := "PASS test_main.py::test_add_positive\nFAIL test_main.py::test_add_negative\n"

	client := newFakeJudge0(t, []string{referenceOutput, starterOutput})

	result, err := RunHarness(context.Background(), client, files, []string{"add"}, methodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !result.Passed {
		t.Fatalf("expected gate to pass when at least one test fails per changed method, got Reasons: %v", result.Reasons)
	}
}

func TestRunHarness_FailsWhenTestSuiteHasUncoveredTest(t *testing.T) {
	// The reference run actually executes test_extra (it's a real test_*.py
	// function the runner discovered and ran), but it's absent from
	// harnessMethodTests entirely — the test-suite agent's self-report is
	// incomplete. The gate must not silently ignore it.
	referenceOutput := passingOutput + "PASS test_main.py::test_extra\n"
	var postCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			postCalls++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{"id": 3, "description": "Accepted"},
			"stdout": base64.StdEncoding.EncodeToString([]byte(referenceOutput)),
		})
	}))
	t.Cleanup(server.Close)
	client := judge0.NewClient(server.URL, "test-key")

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if !containsSubstring(result.Reasons, "not covered by method_tests") {
		t.Fatalf("expected an uncovered-test reason, got %v", result.Reasons)
	}
	if !containsCategory(result.Categories, CategoryTestCoverage) {
		t.Fatalf("expected CategoryTestCoverage, got %v", result.Categories)
	}
	if postCalls != 1 {
		t.Fatalf("expected the starter to be skipped once coverage fails, got %d submission(s)", postCalls)
	}
}

func TestRunHarness_ReturnsErrorWhenSubmissionDoesNotReachAccepted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			// 5 = Time Limit Exceeded: a real terminal status, but not
			// Accepted, so stdout (empty here) must not be trusted as test
			// outcomes.
			"status": map[string]any{"id": 5, "description": "Time Limit Exceeded"},
			"stdout": base64.StdEncoding.EncodeToString([]byte(passingOutput)),
		})
	}))
	t.Cleanup(server.Close)
	client := judge0.NewClient(server.URL, "test-key")

	_, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "did not reach Accepted status") {
		t.Fatalf("expected error to identify the non-Accepted status, got: %v", err)
	}
}

func TestRunHarness_FailsWhenStarterCrashes(t *testing.T) {
	client := newFakeJudge0(t, []string{passingOutput, ""})

	result, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected gate to fail")
	}
	if !containsSubstring(result.Reasons, "starter code crashed") {
		t.Fatalf("expected a starter-crash reason, got %v", result.Reasons)
	}
	if !containsCategory(result.Categories, CategoryStarterCrashed) {
		t.Fatalf("expected CategoryStarterCrashed, got %v", result.Categories)
	}
}

func TestRunHarness_ReturnsErrorOnJudge0Failure(t *testing.T) {
	client := newFailingJudge0(t, http.StatusInternalServerError)

	_, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "running reference solution") {
		t.Fatalf("expected error to identify the reference stage, got %v", err)
	}
}

func TestRunHarness_DoesNotRunStarterWhenReferenceFails(t *testing.T) {
	var postCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			postCalls++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{"id": 3, "description": "Accepted"},
			"stdout": base64.StdEncoding.EncodeToString([]byte(failingAddOutput)),
		})
	}))
	t.Cleanup(server.Close)
	client := judge0.NewClient(server.URL, "test-key")

	_, err := RunHarness(context.Background(), client, harnessFiles, []string{"add"}, harnessMethodTests)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if postCalls != 1 {
		t.Fatalf("expected exactly 1 submission (reference only, starter skipped), got %d", postCalls)
	}
}

func containsSubstring(reasons []string, substr string) bool {
	for _, r := range reasons {
		if strings.Contains(r, substr) {
			return true
		}
	}
	return false
}

func containsCategory(categories []Category, want Category) bool {
	return slices.Contains(categories, want)
}
