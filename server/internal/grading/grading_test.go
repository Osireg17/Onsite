package grading

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

var testFiles = []problems.ProblemFile{
	{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
}
var testTests = []problems.ProblemFile{
	{Path: "test_main.py", Content: "from main import add\n", Role: problems.RoleTest},
}

// newFakeJudge0 returns a Client backed by an httptest server that answers
// every submission immediately with the given status id and stdout.
func newFakeJudge0(t *testing.T, statusID int, statusDescription, stdout string) *judge0.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{"id": statusID, "description": statusDescription},
			"stdout": base64.StdEncoding.EncodeToString([]byte(stdout)),
		})
	}))
	t.Cleanup(server.Close)
	return judge0.NewClient(server.URL, "test-key")
}

func TestRun_AcceptedParsesOutcomes(t *testing.T) {
	client := newFakeJudge0(t, 3, "Accepted", "PASS test_main.py::test_add\nFAIL test_main.py::test_sub\n")

	result, outcomes, err := Run(context.Background(), client, testFiles, testTests, judge0.Limits{CPUTimeSeconds: 10, MemoryKB: 256000})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.StatusID != 3 {
		t.Errorf("expected StatusID 3, got %d", result.StatusID)
	}
	if len(outcomes) != 2 {
		t.Fatalf("expected 2 outcomes, got %d: %v", len(outcomes), outcomes)
	}
	if !outcomes["test_main.py::test_add"] {
		t.Error("expected test_add to have passed")
	}
	if outcomes["test_main.py::test_sub"] {
		t.Error("expected test_sub to have failed")
	}
}

func TestRun_NonAcceptedStatusIsNotAnError(t *testing.T) {
	// A non-Accepted terminal status (e.g. Time Limit Exceeded) is a valid
	// outcome for Run to hand back — Run itself does not decide what a
	// non-Accepted status means, that's left to the caller.
	client := newFakeJudge0(t, 5, "Time Limit Exceeded", "")

	result, outcomes, err := Run(context.Background(), client, testFiles, testTests, judge0.Limits{CPUTimeSeconds: 10, MemoryKB: 256000})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.StatusID != 5 {
		t.Errorf("expected StatusID 5, got %d", result.StatusID)
	}
	if len(outcomes) != 0 {
		t.Errorf("expected no parsed outcomes, got %v", outcomes)
	}
}

func TestRun_Judge0ClientErrorReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	client := judge0.NewClient(server.URL, "test-key")

	_, _, err := Run(context.Background(), client, testFiles, testTests, judge0.Limits{CPUTimeSeconds: 10, MemoryKB: 256000})
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func TestParseTracebacks_Empty(t *testing.T) {
	got := ParseTracebacks("")
	if len(got) != 0 {
		t.Errorf("expected empty map, got %v", got)
	}
}

func TestParseTracebacks_AllPassing(t *testing.T) {
	// No ---TRACEBACK delimiters in stderr when all tests pass
	got := ParseTracebacks("some stray output\nwithout any delimiter lines\n")
	if len(got) != 0 {
		t.Errorf("expected empty map for all-passing stderr, got %v", got)
	}
}

func TestParseTracebacks_SingleFailingTest(t *testing.T) {
	stderr := "---TRACEBACK test_main.py::test_add\nTraceback (most recent call last):\n  File \"test_main.py\", line 4, in test_add\n    assert add(1, 2) == 4\nAssertionError\n"
	got := ParseTracebacks(stderr)
	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d: %v", len(got), got)
	}
	msg, ok := got["test_main.py::test_add"]
	if !ok {
		t.Fatal("expected key test_main.py::test_add not found")
	}
	if msg == "" {
		t.Error("expected non-empty traceback message")
	}
}

func TestParseTracebacks_MultipleFailingTests(t *testing.T) {
	stderr := "" +
		"---TRACEBACK test_main.py::test_add\nAssertionError: expected 4\n" +
		"---TRACEBACK test_main.py::test_sub\nAssertionError: expected 0\n"
	got := ParseTracebacks(stderr)
	if len(got) != 2 {
		t.Fatalf("expected 2 entries, got %d: %v", len(got), got)
	}
	if _, ok := got["test_main.py::test_add"]; !ok {
		t.Error("missing test_add traceback")
	}
	if _, ok := got["test_main.py::test_sub"]; !ok {
		t.Error("missing test_sub traceback")
	}
}

func TestParseTracebacks_ModuleImportError(t *testing.T) {
	// Module-level import failure: runner emits "---TRACEBACK path" (no ::name)
	stderr := "---TRACEBACK test_main.py\nTraceback (most recent call last):\n  File \"test_main.py\", line 1\n    def bad syntax\nSyntaxError: invalid syntax\n"
	got := ParseTracebacks(stderr)
	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d: %v", len(got), got)
	}
	msg, ok := got["test_main.py"]
	if !ok {
		t.Fatal("expected key test_main.py not found")
	}
	if msg == "" {
		t.Error("expected non-empty traceback message")
	}
}
