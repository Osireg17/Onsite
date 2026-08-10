package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
)

const pipelineReferenceJSON = `{"files":[
	{"path":"main.py","content":"def add(a, b):\n    return a + b\n","role":"source"},
	{"path":"README.md","content":"# Spec\n\n` + "`add(a, b)`" + `\n","role":"spec"}
]}`

const pipelineTransformJSON = `{"sufficient":true,"files":[
	{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"}
]}`

const pipelineTestSuiteJSON = `{"files":[
	{"path":"test_main.py","content":"from main import add\n\ndef test_add():\n    assert add(1, 2) == 3\n","role":"test"}
]}`

func TestGeneratePipeline_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{
		responses:          []string{pipelineReferenceJSON},
		transformResponses: []string{pipelineTransformJSON},
		testSuiteResponses: []string{pipelineTestSuiteJSON},
	}

	files, err := GeneratePipeline(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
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

func TestGeneratePipeline_PropagatesReferenceError(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, err := GeneratePipeline(context.Background(), model, testSeed)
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

	_, err := GeneratePipeline(context.Background(), model, testSeed)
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

	_, err := GeneratePipeline(context.Background(), model, testSeed)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "test suite generation failed") {
		t.Fatalf("expected the error to be wrapped with the failing stage, got %q", err.Error())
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

	merged := mergeFiles(referenceFiles, transformFiles, testSuiteFiles)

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

	merged := mergeFiles(referenceFiles, referenceFiles, referenceFiles)

	if len(merged) != 1 {
		t.Fatalf("expected a merge with no new files from either branch to return just the reference files, got %d", len(merged))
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
