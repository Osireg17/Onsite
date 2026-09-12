package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/problems"
)

var consistencyTestFiles = []problems.ProblemFile{
	{Path: "users.py", Content: "def get_user(user_id: int) -> str:\n    return str(user_id)\n", Role: problems.RoleSource},
	{Path: "README.md", Content: "# API\n\n`get_user(user_id: int) -> str`\n", Role: problems.RoleSpec},
}

func TestCheckSpecCodeConsistency_Passes(t *testing.T) {
	model := &fakeModel{consistencyResponses: []string{`{"passed":true,"mismatches":[]}`}}

	result, err := CheckSpecCodeConsistency(context.Background(), model, consistencyTestFiles)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !result.Passed {
		t.Fatalf("expected consistency check to pass, got %#v", result)
	}
	if len(model.prompts) != 1 || !strings.Contains(model.prompts[0], "get_user(user_id: int)") {
		t.Fatalf("expected prompt to include the spec, got %#v", model.prompts)
	}
}

func TestCheckSpecCodeConsistency_ReturnsMismatches(t *testing.T) {
	model := &fakeModel{consistencyResponses: []string{`{"passed":false,"mismatches":["Spec declares user_id: int, source declares user_id: str"]}`}}

	result, err := CheckSpecCodeConsistency(context.Background(), model, consistencyTestFiles)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected consistency check to fail")
	}
	if len(result.Mismatches) != 1 || !strings.Contains(result.Mismatches[0], "user_id") {
		t.Fatalf("expected mismatch details, got %#v", result.Mismatches)
	}
}

func TestCheckSpecCodeConsistency_FailureWithoutMismatchesGetsDefaultReason(t *testing.T) {
	model := &fakeModel{consistencyResponses: []string{`{"passed":false,"mismatches":[]}`}}

	result, err := CheckSpecCodeConsistency(context.Background(), model, consistencyTestFiles)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed {
		t.Fatal("expected consistency check to fail")
	}
	if len(result.Mismatches) == 0 {
		t.Fatal("expected a default mismatch reason when the model reports failure with no mismatches")
	}
}

func TestGenerateReference_RetriesConsistencyWithLatestMismatch(t *testing.T) {
	model := &fakeModel{
		responses: []string{validReferenceJSON, validReferenceJSON},
		consistencyResponses: []string{
			`{"passed":false,"mismatches":["Spec declares get_user(user_id: int), source declares get_user(id: str)"]}`,
			`{"passed":true,"mismatches":[]}`,
		},
	}

	result, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected consistency retry to recover, got %v", err)
	}
	if len(result.Files) != 2 {
		t.Fatalf("expected two files, got %d", len(result.Files))
	}
	if len(model.prompts) != 4 {
		t.Fatalf("expected two generation and two consistency calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[2], "source declares get_user(id: str)") {
		t.Fatalf("expected latest mismatch in retry prompt, got %q", model.prompts[2])
	}
	if !strings.Contains(model.prompts[2], "main.py") || !strings.Contains(model.prompts[2], "def add(a, b):") {
		t.Fatalf("expected the failing artifact's files to be included in the retry prompt, got %q", model.prompts[2])
	}
}

func TestGenerateReference_GivesUpAfterConsistencyRetries(t *testing.T) {
	model := &fakeModel{
		responses:            []string{validReferenceJSON},
		consistencyResponses: []string{`{"passed":false,"mismatches":["parameter type mismatch"]}`},
	}

	_, err := GenerateReference(context.Background(), model, testSeed)
	if err == nil {
		t.Fatal("expected consistency exhaustion error")
	}
	if !strings.Contains(err.Error(), "parameter type mismatch") {
		t.Fatalf("expected final mismatch in error, got %q", err)
	}
	if len(model.prompts) != maxConsistencyRetries*2 {
		t.Fatalf("expected %d calls, got %d", maxConsistencyRetries*2, len(model.prompts))
	}
}
