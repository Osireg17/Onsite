package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/qa"
)

var verifyTestFailures = []qa.StarterFailure{{
	TestID:     "test_users.py::test_get_user",
	Methods:    []string{"get_user"},
	TestSource: "def test_get_user():\n    assert get_user(1) == \"1\"",
	Traceback:  "NotImplementedError",
}}

func TestVerifyProblemStatement_Passes(t *testing.T) {
	model := &fakeModel{verifyResponses: []string{`{"passed":true,"mismatches":["ignored"]}`}}

	verdict, err := VerifyProblemStatement(context.Background(), model, problemTestFiles, "Implement get_user.", []string{"get_user"}, verifyTestFailures)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !verdict.Passed || len(verdict.Mismatches) != 0 {
		t.Fatalf("expected a pass with no mismatches, got %#v", verdict)
	}
}

func TestVerifyProblemStatement_ReturnsMismatches(t *testing.T) {
	model := &fakeModel{verifyResponses: []string{`{"passed":false,"mismatches":["claims get_user ignores as_of, but no failure shows that"]}`}}

	verdict, err := VerifyProblemStatement(context.Background(), model, problemTestFiles, "get_user ignores as_of.", []string{"get_user"}, verifyTestFailures)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if verdict.Passed || len(verdict.Mismatches) != 1 || !strings.Contains(verdict.Mismatches[0], "as_of") {
		t.Fatalf("expected the mismatch to come through, got %#v", verdict)
	}
}

func TestVerifyProblemStatement_FailureWithoutMismatchesGetsDefaultReason(t *testing.T) {
	model := &fakeModel{verifyResponses: []string{`{"passed":false,"mismatches":[]}`}}

	verdict, err := VerifyProblemStatement(context.Background(), model, problemTestFiles, "x", []string{"get_user"}, verifyTestFailures)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if verdict.Passed || len(verdict.Mismatches) == 0 {
		t.Fatalf("expected a default reason so the writer always has feedback, got %#v", verdict)
	}
}

func TestVerifyProblemStatement_PromptCarriesStatementAndEvidence(t *testing.T) {
	model := &fakeModel{}

	if _, err := VerifyProblemStatement(context.Background(), model, problemTestFiles, "Implement get_user.", []string{"get_user"}, verifyTestFailures); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	prompt := model.prompts[0]
	for _, want := range []string{"Implement get_user.", "test_users.py::test_get_user", "NotImplementedError", "assert get_user(1)", "raise NotImplementedError"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("expected prompt to contain %q, got:\n%s", want, prompt)
		}
	}
}

func TestVerifyProblemStatement_InputErrors(t *testing.T) {
	spec := problems.ProblemFile{Path: "README.md", Content: "# API", Role: problems.RoleSpec}
	starter := problems.ProblemFile{Path: "users.py", Content: "x = 1", Role: problems.RoleStarter}

	tests := []struct {
		name     string
		files    []problems.ProblemFile
		changed  []string
		failures []qa.StarterFailure
	}{
		{"no spec", []problems.ProblemFile{starter}, []string{"f"}, verifyTestFailures},
		{"two specs", []problems.ProblemFile{spec, {Path: "B.md", Content: "# B", Role: problems.RoleSpec}, starter}, []string{"f"}, verifyTestFailures},
		{"no starter", []problems.ProblemFile{spec}, []string{"f"}, verifyTestFailures},
		{"no changed methods", []problems.ProblemFile{spec, starter}, nil, verifyTestFailures},
		{"no failures", []problems.ProblemFile{spec, starter}, []string{"f"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &fakeModel{}
			_, err := VerifyProblemStatement(context.Background(), model, tt.files, "x", tt.changed, tt.failures)
			if err == nil {
				t.Fatal("expected an error")
			}
			if len(model.prompts) != 0 {
				t.Fatalf("expected no model call on invalid input, got %d", len(model.prompts))
			}
		})
	}
}
