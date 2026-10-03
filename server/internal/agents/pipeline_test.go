package agents

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/qa"
	"github.com/zendev-sh/goai"
)

func TestRunLLMStageLabelsItsOwnTimeout(t *testing.T) {
	err := runLLMStage(context.Background(), "test suite generation", time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "test suite generation timed out after 1ms") {
		t.Fatalf("error = %q, want a named stage timeout", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context deadline exceeded", err)
	}
}

// pipelinePassingOutput and pipelineFailingOutput are the QA harness's
// stdouts for the reference run (must pass) and the starter run (must fail
// test_add, since that's the only changed method) respectively.
const pipelinePassingOutput = "PASS test_main.py::test_add\n"
const pipelineFailingOutput = "FAIL test_main.py::test_add\n"

// newFakePipelineJudge0 returns a Client backed by an httptest server that
// answers every submission immediately (status Accepted) with stdouts in
// order, one per Run call — the first for the reference run, the second for
// the starter run.
func newFakePipelineJudge0(t *testing.T, stdouts ...string) *judge0.Client {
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

const pipelineReferenceJSON = `{"title":"Add Two Numbers","files":[
	{"path":"main.py","content":"def add(a, b):\n    return a + b\n","role":"source"},
	{"path":"README.md","content":"# Spec\n\n` + "`add(a, b)`" + `\n","role":"spec"}
]}`

const pipelineTransformJSON = `{"sufficient":true,"files":[
	{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"}
],"changed_methods":["add"]}`

const pipelineTestSuiteJSON = `{"files":[
	{"path":"test_main.py","content":"from main import add\n\ndef test_add():\n    assert add(1, 2) == 3\n","role":"test"}
],"method_tests":{"add":["test_main.py::test_add"]}}`

func TestGeneratePipeline_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		problemResponses:   []string{validProblemJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	judge0Client := newFakePipelineJudge0(t, pipelinePassingOutput, pipelineFailingOutput)

	files, title, harnessResult, err := GeneratePipeline(context.Background(), model, judge0Client, testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !harnessResult.Passed {
		t.Fatalf("expected the QA harness gate to pass, got Reasons: %v", harnessResult.Reasons)
	}
	if title != "Add Two Numbers" {
		t.Fatalf("expected the reference stage's title to be returned, got %q", title)
	}
	if len(files) != 5 {
		t.Fatalf("expected 5 files (source + spec + starter + test + problem), got %d", len(files))
	}

	roleCounts := make(map[problems.FileRole]int)
	for _, f := range files {
		roleCounts[f.Role]++
	}
	for role, want := range map[problems.FileRole]int{
		problems.RoleSource:  1,
		problems.RoleSpec:    1,
		problems.RoleStarter: 1,
		problems.RoleTest:    1,
		problems.RoleProblem: 1,
	} {
		if roleCounts[role] != want {
			t.Errorf("expected %d file(s) with role %q, got %d", want, role, roleCounts[role])
		}
	}
}

func TestGeneratePipeline_PropagatesReferenceError(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, _, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "reference implementation generation failed") {
		t.Fatalf("expected the error to be wrapped with the failing stage, got %q", err.Error())
	}
}

func TestGeneratePipeline_PropagatesTransformError(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{`{"sufficient":false,"files":[]}`},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	_, _, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "transform generation failed") {
		t.Fatalf("expected the error to be wrapped with the failing stage, got %q", err.Error())
	}
}

func TestGeneratePipeline_PropagatesTestSuiteError(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		problemResponses:   []string{validProblemJSON},
		testSuiteResponses: []string{`{"files":[]}`},
	}

	_, _, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "test suite generation failed") {
		t.Fatalf("expected the error to be wrapped with the failing stage, got %q", err.Error())
	}
}

func TestGeneratePipeline_PropagatesAlignmentError(t *testing.T) {
	// transform reports changing "subtract", but the test suite's
	// method_tests mapping only knows about "add" — the two model calls
	// disagree, and the harness has nothing to verify "subtract" against.
	misalignedTransformJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"}
	],"changed_methods":["subtract"]}`

	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{misalignedTransformJSON},
		problemResponses:   []string{validProblemJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	// judge0Client is nil deliberately: if the alignment check failed to
	// short-circuit before the harness call, RunHarness would panic on a
	// nil client rather than this test silently passing.
	_, _, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "not present in the test suite's method_tests mapping") {
		t.Fatalf("expected an alignment error, got %q", err.Error())
	}
}

func TestGeneratePipeline_PropagatesProblemStatementError(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		problemResponses:   []string{`{"statement":""}`},
	}

	_, _, _, err := GeneratePipeline(context.Background(), model, newFakePipelineJudge0(t), testSeed)
	if err == nil {
		t.Fatal("expected an error when the problem statement stage fails")
	}
	if !strings.Contains(err.Error(), "problem statement") {
		t.Fatalf("expected the error to name the problem statement stage, got %v", err)
	}
}

const rewrittenProblemJSON = `{"statement":"A rewritten statement."}`

func TestGeneratePipeline_RewritesRejectedStatementWithFeedback(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
		problemResponses:   []string{validProblemJSON, rewrittenProblemJSON},
		verifyResponses: []string{
			`{"passed":false,"mismatches":["claims add ignores its second argument, which no failure shows"]}`,
			`{"passed":true,"mismatches":[]}`,
		},
	}

	files, _, harnessResult, err := GeneratePipeline(context.Background(), model, newFakePipelineJudge0(t, pipelinePassingOutput, pipelineFailingOutput), testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !harnessResult.Passed {
		t.Fatalf("expected the rewrite to be accepted, got Reasons: %v", harnessResult.Reasons)
	}

	var statement string
	for _, f := range files {
		if f.Role == problems.RoleProblem {
			statement = f.Content
		}
	}
	if statement != "A rewritten statement." {
		t.Fatalf("expected the rewritten statement to be the one kept, got %q", statement)
	}

	var rewritePrompt string
	for _, p := range model.prompts {
		if strings.Contains(p, "<reviewer-feedback>") {
			rewritePrompt = p
		}
	}
	if !strings.Contains(rewritePrompt, "ignores its second argument") {
		t.Fatalf("expected the verifier's feedback in the rewrite prompt, got:\n%s", rewritePrompt)
	}
}

func TestGeneratePipeline_DiscardsStatementRejectedAfterTwoRewrites(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
		problemResponses:   []string{validProblemJSON, rewrittenProblemJSON, rewrittenProblemJSON},
		verifyResponses:    []string{`{"passed":false,"mismatches":["names the wrong function","claims a symptom no failure shows"]}`},
	}

	_, _, harnessResult, err := GeneratePipeline(context.Background(), model, newFakePipelineJudge0(t, pipelinePassingOutput, pipelineFailingOutput), testSeed)
	if err != nil {
		t.Fatalf("a rejected statement is a gate failure, not an error; got %v", err)
	}
	if harnessResult.Passed {
		t.Fatal("expected the problem to be discarded")
	}
	if len(harnessResult.Reasons) != 2 || len(harnessResult.Categories) != len(harnessResult.Reasons) {
		t.Fatalf("Reasons and Categories are parallel slices; got %d reasons and %d categories", len(harnessResult.Reasons), len(harnessResult.Categories))
	}
	for _, category := range harnessResult.Categories {
		if category != qa.CategoryProblemStatement {
			t.Fatalf("expected the problem_statement category, got %v", harnessResult.Categories)
		}
	}
	if !strings.Contains(strings.Join(harnessResult.Reasons, " "), "names the wrong function") {
		t.Fatalf("expected the verifier's reason to be kept, got %v", harnessResult.Reasons)
	}
	if model.problemIndex != 1+maxProblemStatementRetries || model.verifyIndex != 1+maxProblemStatementRetries {
		t.Fatalf("expected %d writes and %d verifications, got %d and %d", 1+maxProblemStatementRetries, 1+maxProblemStatementRetries, model.problemIndex, model.verifyIndex)
	}
}

func TestGeneratePipeline_SkipsVerificationWhenHarnessFails(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
		problemResponses:   []string{validProblemJSON},
		verifyResponses:    []string{`{"passed":false,"mismatches":["should never be asked"]}`},
	}

	// The starter passes every test, so the harness rejects it before any
	// failures exist to verify the statement against.
	_, _, harnessResult, err := GeneratePipeline(context.Background(), model, newFakePipelineJudge0(t, pipelinePassingOutput, pipelinePassingOutput), testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if harnessResult.Passed {
		t.Fatal("expected the harness to reject the starter")
	}
	if model.verifyIndex != 0 {
		t.Fatalf("expected no verification when the harness fails, got %d", model.verifyIndex)
	}
}

func TestValidateMethodAlignment(t *testing.T) {
	tests := []struct {
		name           string
		changedMethods []string
		methodTests    map[string][]string
		wantErr        bool
	}{
		{
			name:           "aligned",
			changedMethods: []string{"add"},
			methodTests:    map[string][]string{"add": {"test_main.py::test_add"}},
			wantErr:        false,
		},
		{
			name:           "changed method missing from mapping",
			changedMethods: []string{"subtract"},
			methodTests:    map[string][]string{"add": {"test_main.py::test_add"}},
			wantErr:        true,
		},
		{
			name:           "no changed methods reported",
			changedMethods: nil,
			methodTests:    map[string][]string{"add": {"test_main.py::test_add"}},
			wantErr:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateMethodAlignment(tt.changedMethods, tt.methodTests)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateMethodAlignment() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestMergeFiles(t *testing.T) {
	referenceFiles := []problems.ProblemFile{
		{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
		{Path: "README.md", Content: "# Spec\n", Role: problems.RoleSpec},
	}
	transformFiles := append(cloneFiles(referenceFiles), problems.ProblemFile{
		Path: "main.py", Content: "def add(a, b):\n    return a - b\n", Role: problems.RoleStarter,
	})
	testSuiteFiles := append(cloneFiles(referenceFiles), problems.ProblemFile{
		Path: "test_main.py", Content: "assert True\n", Role: problems.RoleTest,
	})

	problemFile := problems.ProblemFile{Path: ProblemStatementPath, Content: "Fix add.", Role: problems.RoleProblem}

	merged, err := mergeFiles(referenceFiles, transformFiles, testSuiteFiles, problemFile)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(merged) != 5 {
		t.Fatalf("expected 5 files (2 reference + 1 starter + 1 test + 1 problem), got %d", len(merged))
	}

	roleCounts := make(map[problems.FileRole]int)
	for _, f := range merged {
		roleCounts[f.Role]++
	}
	for role, want := range map[problems.FileRole]int{
		problems.RoleSource:  1,
		problems.RoleSpec:    1,
		problems.RoleStarter: 1,
		problems.RoleTest:    1,
		problems.RoleProblem: 1,
	} {
		if roleCounts[role] != want {
			t.Errorf("expected %d file(s) with role %q (no duplication from either branch echoing the reference files back), got %d", want, role, roleCounts[role])
		}
	}
}

func TestMergeFiles_HandlesBranchesWithNoNewFiles(t *testing.T) {
	referenceFiles := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleSource},
	}

	problemFile := problems.ProblemFile{Path: ProblemStatementPath, Content: "Fix add.", Role: problems.RoleProblem}

	merged, err := mergeFiles(referenceFiles, referenceFiles, referenceFiles, problemFile)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(merged) != 2 {
		t.Fatalf("expected a merge with no new branch files to return the reference files plus the problem statement, got %d", len(merged))
	}
}

func TestMergeFiles_RejectsUnsafePath(t *testing.T) {
	referenceFiles := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleSource},
	}
	testSuiteFiles := append(cloneFiles(referenceFiles), problems.ProblemFile{
		Path: "../../etc/passwd", Content: "malicious", Role: problems.RoleTest,
	})

	problemFile := problems.ProblemFile{Path: ProblemStatementPath, Content: "Fix add.", Role: problems.RoleProblem}

	_, err := mergeFiles(referenceFiles, referenceFiles, testSuiteFiles, problemFile)
	if err == nil {
		t.Fatal("expected an error for a path escaping its base directory, got nil")
	}
	if !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("expected error to identify the unsafe path, got: %v", err)
	}
}

func TestCloneFiles_IsIndependentOfSource(t *testing.T) {
	original := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleSource},
	}

	clone := cloneFiles(original)
	clone = append(clone, problems.ProblemFile{Path: "extra.py", Content: "pass", Role: problems.RoleSource})
	clone[0].Content = "mutated"

	if len(original) != 1 {
		t.Fatalf("expected the original to be unaffected by appends to the clone, got length %d", len(original))
	}
	if original[0].Content != "pass" {
		t.Fatalf("expected the original's content to be unaffected by mutating the clone, got %q", original[0].Content)
	}
}
