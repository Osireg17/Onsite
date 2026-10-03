package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

var problemTestFiles = []problems.ProblemFile{
	{Path: "users.py", Content: "def get_user(user_id: int) -> str:\n    return str(user_id)\n", Role: problems.RoleSource},
	{Path: "users.py", Content: "def get_user(user_id: int) -> str:\n    raise NotImplementedError\n", Role: problems.RoleStarter},
	{Path: "README.md", Content: "# API\n\n`get_user(user_id: int) -> str`\n", Role: problems.RoleSpec},
}

const validProblemJSON = `{"statement":"A tiny user lookup service.\n\n## Your task\n\n- ` + "`get_user`" + `: implement it as the README describes."}`

func TestGenerateProblemStatement_ReturnsProblemFile(t *testing.T) {
	model := &fakeModel{problemResponses: []string{validProblemJSON}}

	file, err := GenerateProblemStatement(context.Background(), model, problemTestFiles, generation.TaskStubCompletion, []string{"get_user"}, nil)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if file.Path != ProblemStatementPath || file.Role != problems.RoleProblem {
		t.Fatalf("expected %s with role problem, got %q with role %q", ProblemStatementPath, file.Path, file.Role)
	}
	if !strings.Contains(file.Content, "Your task") {
		t.Fatalf("expected the model's statement as content, got %q", file.Content)
	}
}

func TestGenerateProblemStatement_PromptHasSpecStarterAndChangedFunctionsButNotSource(t *testing.T) {
	model := &fakeModel{problemResponses: []string{validProblemJSON}}

	if _, err := GenerateProblemStatement(context.Background(), model, problemTestFiles, generation.TaskStubCompletion, []string{"get_user"}, nil); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	prompt := model.prompts[0]
	for _, want := range []string{"get_user(user_id: int) -> str", "raise NotImplementedError", "<changed-functions>\nget_user"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("expected prompt to contain %q, got:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "return str(user_id)") {
		t.Errorf("prompt leaked the reference implementation:\n%s", prompt)
	}
}

func TestGenerateProblemStatement_FeedbackReachesPrompt(t *testing.T) {
	model := &fakeModel{problemResponses: []string{validProblemJSON}}

	_, err := GenerateProblemStatement(context.Background(), model, problemTestFiles, generation.TaskStubCompletion, []string{"get_user"}, []string{"names the wrong function"})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !strings.Contains(model.prompts[0], "names the wrong function") {
		t.Fatalf("expected feedback in prompt, got:\n%s", model.prompts[0])
	}
}

func TestGenerateProblemStatement_NoFeedbackSectionOnFirstAttempt(t *testing.T) {
	model := &fakeModel{problemResponses: []string{validProblemJSON}}

	if _, err := GenerateProblemStatement(context.Background(), model, problemTestFiles, generation.TaskStubCompletion, []string{"get_user"}, nil); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if strings.Contains(model.prompts[0], "reviewer-feedback") {
		t.Fatalf("first attempt should carry no feedback section, got:\n%s", model.prompts[0])
	}
}

func TestGenerateProblemStatement_InputErrors(t *testing.T) {
	spec := problems.ProblemFile{Path: "README.md", Content: "# API", Role: problems.RoleSpec}
	starter := problems.ProblemFile{Path: "users.py", Content: "x = 1", Role: problems.RoleStarter}

	tests := []struct {
		name    string
		files   []problems.ProblemFile
		changed []string
	}{
		{"no spec", []problems.ProblemFile{starter}, []string{"f"}},
		{"two specs", []problems.ProblemFile{spec, {Path: "B.md", Content: "# B", Role: problems.RoleSpec}, starter}, []string{"f"}},
		{"no starter", []problems.ProblemFile{spec}, []string{"f"}},
		{"no changed methods", []problems.ProblemFile{spec, starter}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &fakeModel{problemResponses: []string{validProblemJSON}}
			_, err := GenerateProblemStatement(context.Background(), model, tt.files, generation.TaskBugFix, tt.changed, nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			if len(model.prompts) != 0 {
				t.Fatalf("expected no model call on invalid input, got %d", len(model.prompts))
			}
		})
	}
}

func TestGenerateProblemStatement_RetriesBlankStatement(t *testing.T) {
	model := &fakeModel{problemResponses: []string{`{"statement":"   "}`, validProblemJSON}}

	file, err := GenerateProblemStatement(context.Background(), model, problemTestFiles, generation.TaskStubCompletion, []string{"get_user"}, nil)
	if err != nil {
		t.Fatalf("expected the retry to succeed, got %v", err)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected 2 model calls, got %d", len(model.prompts))
	}
	if strings.TrimSpace(file.Content) == "" {
		t.Fatal("expected non-blank content")
	}
}

func TestGenerateProblemStatement_GivesUpAfterRepeatedBlankStatements(t *testing.T) {
	model := &fakeModel{problemResponses: []string{`{"statement":""}`}}

	_, err := GenerateProblemStatement(context.Background(), model, problemTestFiles, generation.TaskStubCompletion, []string{"get_user"}, nil)
	if err == nil {
		t.Fatal("expected an error after exhausting retries")
	}
	if len(model.prompts) != maxProblemShapeRetries {
		t.Fatalf("expected %d model calls, got %d", maxProblemShapeRetries, len(model.prompts))
	}
}
