package agents

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
)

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

const pipelineReferenceJSON = `{"files":[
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
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	judge0Client := newFakePipelineJudge0(t, pipelinePassingOutput, pipelineFailingOutput)

	files, harnessResult, err := GeneratePipeline(context.Background(), model, judge0Client, testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !harnessResult.Passed {
		t.Fatalf("expected the QA harness gate to pass, got Reasons: %v", harnessResult.Reasons)
	}
	if len(files) != 4 {
		t.Fatalf("expected 4 files (source + spec + starter + test), got %d", len(files))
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
	} {
		if roleCounts[role] != want {
			t.Errorf("expected %d file(s) with role %q, got %d", want, role, roleCounts[role])
		}
	}
}

func TestGeneratePipeline_RetriesTransformOnStarterUnderFailed(t *testing.T) {
	// First transform response doesn't actually break test_add (starter
	// passes when it should fail) — an under-failed defect. Second transform
	// response is the real one, which does break it.
	insufficientTransformJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a + b\n","role":"starter"}
	],"changed_methods":["add"]}`

	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{insufficientTransformJSON, pipelineTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	// Attempt 1: reference passes, starter also passes (wrong — should have
	// failed test_add). Attempt 2 (after transform regenerates): reference
	// passes, starter fails test_add as expected.
	judge0Client := newFakePipelineJudge0(t,
		pipelinePassingOutput, pipelinePassingOutput,
		pipelinePassingOutput, pipelineFailingOutput,
	)

	files, harnessResult, err := GeneratePipeline(context.Background(), model, judge0Client, testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !harnessResult.Passed {
		t.Fatalf("expected the QA harness gate to pass after retry, got Reasons: %v", harnessResult.Reasons)
	}
	if len(files) != 4 {
		t.Fatalf("expected 4 files, got %d", len(files))
	}
}

func TestGeneratePipeline_GivesUpAfterExhaustingRetriesForACategory(t *testing.T) {
	// Every transform attempt produces the same insufficient starter code —
	// starter never fails test_add, so the category never clears.
	insufficientTransformJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a + b\n","role":"starter"}
	],"changed_methods":["add"]}`

	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{insufficientTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	// maxHarnessRetries+1 total harness attempts, each with a passing
	// reference run and a passing (wrong) starter run.
	var stdouts []string
	for range maxHarnessRetries + 1 {
		stdouts = append(stdouts, pipelinePassingOutput, pipelinePassingOutput)
	}
	judge0Client := newFakePipelineJudge0(t, stdouts...)

	files, harnessResult, err := GeneratePipeline(context.Background(), model, judge0Client, testSeed)
	if err != nil {
		t.Fatalf("expected no error (a persisted gate failure is not an error), got %v", err)
	}
	if harnessResult.Passed {
		t.Fatal("expected the QA harness gate to still be failing after exhausting retries")
	}
	if files == nil {
		t.Fatal("expected the last attempt's merged files to be returned even on a persisted failure")
	}

	// 1 initial transform call + maxHarnessRetries regenerations.
	if model.transformIndex != maxHarnessRetries+1 {
		t.Fatalf("expected transform to be called %d times (1 initial + %d retries), got %d", maxHarnessRetries+1, maxHarnessRetries, model.transformIndex)
	}
}

func TestGeneratePipeline_ReferenceFailureCascadesToTransformAndTestSuite(t *testing.T) {
	// First reference is broken (fails its own test). Second reference is
	// correct. Transform and test-suite are only ever asked once each here
	// because generateAll regenerates all three together on a reference
	// failure — this test verifies the cascade by checking the pipeline
	// still succeeds and consumes exactly one retry from the reference
	// category, not the transform or test-suite categories.
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON, pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	// Attempt 1: reference fails its own test (broken reference).
	// Attempt 2 (after regenerating reference+transform+testsuite):
	// reference passes, starter fails test_add as expected.
	judge0Client := newFakePipelineJudge0(t,
		pipelineFailingOutput,
		pipelinePassingOutput, pipelineFailingOutput,
	)

	files, harnessResult, err := GeneratePipeline(context.Background(), model, judge0Client, testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !harnessResult.Passed {
		t.Fatalf("expected the QA harness gate to pass after the reference cascade retry, got Reasons: %v", harnessResult.Reasons)
	}
	if len(files) != 4 {
		t.Fatalf("expected 4 files, got %d", len(files))
	}
}

func TestGeneratePipeline_PropagatesReferenceError(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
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

	_, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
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
		testSuiteResponses: []string{`{"files":[]}`},
	}

	_, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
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
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	// judge0Client is nil deliberately: if the alignment check failed to
	// short-circuit before the harness call, RunHarness would panic on a
	// nil client rather than this test silently passing.
	_, _, err := GeneratePipeline(context.Background(), model, nil, testSeed)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "not present in the test suite's method_tests mapping") {
		t.Fatalf("expected an alignment error, got %q", err.Error())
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

	merged, err := mergeFiles(referenceFiles, transformFiles, testSuiteFiles)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(merged) != 4 {
		t.Fatalf("expected 4 files (2 reference + 1 starter + 1 test), got %d", len(merged))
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

	merged, err := mergeFiles(referenceFiles, referenceFiles, referenceFiles)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(merged) != 1 {
		t.Fatalf("expected a merge with no new files from either branch to return just the reference files, got %d", len(merged))
	}
}

func TestMergeFiles_RejectsUnsafePath(t *testing.T) {
	referenceFiles := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleSource},
	}
	testSuiteFiles := append(cloneFiles(referenceFiles), problems.ProblemFile{
		Path: "../../etc/passwd", Content: "malicious", Role: problems.RoleTest,
	})

	_, err := mergeFiles(referenceFiles, referenceFiles, testSuiteFiles)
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
