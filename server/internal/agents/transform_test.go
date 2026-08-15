package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
)

var transformInputFiles = []problems.ProblemFile{
	{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
	{Path: "helpers.py", Content: "def double(x):\n    return x * 2\n", Role: problems.RoleSource},
	{Path: "README.md", Content: "# Spec\n\n`add(a, b)`, `double(x)`\n", Role: problems.RoleSpec},
}

const validTransformJSON = `{"sufficient":true,"files":[
	{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"},
	{"path":"helpers.py","content":"def double(x):\n    return x * 2\n","role":"starter"}
],"changed_methods":["add"]}`

func TestGenerateTransform_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{responses: []string{validTransformJSON}}

	result, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Files) != 5 {
		t.Fatalf("expected 5 files (3 input + 2 starter), got %d", len(result.Files))
	}
	if len(result.ChangedMethods) != 1 || result.ChangedMethods[0] != "add" {
		t.Fatalf("expected changed methods [add], got %v", result.ChangedMethods)
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call, got %d", len(model.prompts))
	}

	prompt := model.prompts[0]
	if !strings.Contains(prompt, "def add(a, b):") {
		t.Fatalf("expected prompt to include source file content, got %q", prompt)
	}
	if !strings.Contains(prompt, "`add(a, b)`") {
		t.Fatalf("expected prompt to include the spec content, got %q", prompt)
	}
	if !strings.Contains(prompt, string(generation.TaskBugFix)) {
		t.Fatalf("expected prompt to include the task-type combination, got %q", prompt)
	}
}

func TestGenerateTransform_RetriesOnInsufficientSelfReport(t *testing.T) {
	insufficientJSON := `{"sufficient":false,"files":[]}`

	model := &fakeModel{responses: []string{insufficientJSON, validTransformJSON}}

	result, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(result.Files) != 5 {
		t.Fatalf("expected 5 files, got %d", len(result.Files))
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "does not have enough distinct functions") {
		t.Fatalf("expected retry prompt to explain the insufficiency, got %q", model.prompts[1])
	}
}

func TestGenerateTransform_RetriesOnNonStarterRoleInResponse(t *testing.T) {
	wrongRoleJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"source"},
		{"path":"helpers.py","content":"def double(x):\n    return x * 2\n","role":"starter"}
	]}`

	model := &fakeModel{responses: []string{wrongRoleJSON, validTransformJSON}}

	_, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "expected every file to have role") {
		t.Fatalf("expected retry prompt to explain the role violation, got %q", model.prompts[1])
	}
}

func TestGenerateTransform_RetriesOnUnknownPath(t *testing.T) {
	unknownPathJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"},
		{"path":"extra.py","content":"# sneaky\n","role":"starter"}
	]}`

	model := &fakeModel{responses: []string{unknownPathJSON, validTransformJSON}}

	_, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "does not match any reference implementation source file") {
		t.Fatalf("expected retry prompt to explain the unknown path, got %q", model.prompts[1])
	}
}

func TestGenerateTransform_RetriesOnDuplicatePath(t *testing.T) {
	duplicatePathJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"},
		{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"}
	]}`

	model := &fakeModel{responses: []string{duplicatePathJSON, validTransformJSON}}

	_, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "duplicate file path") {
		t.Fatalf("expected retry prompt to mention the duplicate, got %q", model.prompts[1])
	}
}

func TestGenerateTransform_RetriesOnMissingStarterFile(t *testing.T) {
	missingOneJSON := `{"sufficient":true,"files":[
		{"path":"main.py","content":"def add(a, b):\n    return a - b\n","role":"starter"}
	]}`

	model := &fakeModel{responses: []string{missingOneJSON, validTransformJSON}}

	result, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(result.Files) != 5 {
		t.Fatalf("expected 5 files, got %d", len(result.Files))
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "expected a starter counterpart for all") {
		t.Fatalf("expected retry prompt to explain the missing counterpart, got %q", model.prompts[1])
	}
}

func TestGenerateTransform_GivesUpAfterMaxTransformShapeRetries(t *testing.T) {
	insufficientJSON := `{"sufficient":false,"files":[]}`

	model := &fakeModel{responses: []string{insufficientJSON}}

	_, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err == nil {
		t.Fatal("expected an error after exhausting shape retries, got nil")
	}
	if !strings.Contains(err.Error(), "gave up producing a valid transform after 3 attempts") {
		t.Fatalf("expected exhaustion error message, got %q", err.Error())
	}
	if len(model.prompts) != maxTransformShapeRetries {
		t.Fatalf("expected exactly %d calls, got %d", maxTransformShapeRetries, len(model.prompts))
	}
}

func TestGenerateTransform_ErrorsOnMissingSpecFile(t *testing.T) {
	sourceOnly := []problems.ProblemFile{
		{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
	}

	_, err := GenerateTransform(context.Background(), &fakeModel{}, sourceOnly, generation.TaskBugFix, generation.DifficultyEasy)
	if err == nil {
		t.Fatal("expected an error for missing spec file, got nil")
	}
	if !strings.Contains(err.Error(), "requires a spec file") {
		t.Fatalf("expected missing-spec error, got %q", err.Error())
	}
}

func TestGenerateTransform_ErrorsOnMissingSourceFile(t *testing.T) {
	specOnly := []problems.ProblemFile{
		{Path: "README.md", Content: "# Spec\n", Role: problems.RoleSpec},
	}

	_, err := GenerateTransform(context.Background(), &fakeModel{}, specOnly, generation.TaskBugFix, generation.DifficultyEasy)
	if err == nil {
		t.Fatal("expected an error for missing source file, got nil")
	}
	if !strings.Contains(err.Error(), "requires at least one source file") {
		t.Fatalf("expected missing-source error, got %q", err.Error())
	}
}

func TestGenerateTransform_PropagatesGenerateStructuredErrorImmediately(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyEasy)
	if err == nil {
		t.Fatal("expected an error for invalid API key, got nil")
	}
	if !strings.Contains(err.Error(), "invalid or missing API key") {
		t.Fatalf("expected the underlying GenerateStructured error to propagate, got %q", err.Error())
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call — a provider error must not trigger shape retries, got %d", len(model.prompts))
	}
}

func TestBuildTransformPrompt_IncludesGuidanceForEveryTreatmentInCombo(t *testing.T) {
	prompt, _, err := buildTransformPrompt(transformInputFiles, generation.TaskBugFixStubCompletion, generation.DifficultyHard)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !strings.Contains(prompt, "For the bug-fix treatment") {
		t.Fatalf("expected the prompt to include bug-fix guidance for a combo task type, got %q", prompt)
	}
	if !strings.Contains(prompt, "For the stub-completion treatment") {
		t.Fatalf("expected the prompt to include stub-completion guidance for a combo task type, got %q", prompt)
	}
}

func TestObviousnessGuidance(t *testing.T) {
	treatments := []string{
		string(generation.TaskBugFix),
		string(generation.TaskStubCompletion),
		string(generation.TaskFeatureExtension),
	}
	difficulties := []generation.Difficulty{
		generation.DifficultyEasy,
		generation.DifficultyMedium,
		generation.DifficultyHard,
	}

	for _, treatment := range treatments {
		t.Run(treatment, func(t *testing.T) {
			seen := make(map[string]bool, len(difficulties))
			for _, difficulty := range difficulties {
				guidance := obviousnessGuidance(treatment, difficulty)
				if guidance == "" {
					t.Fatalf("expected non-empty guidance for treatment %q at difficulty %q", treatment, difficulty)
				}
				if seen[guidance] {
					t.Fatalf("expected distinct guidance per difficulty tier, got a repeat at %q: %q", difficulty, guidance)
				}
				seen[guidance] = true
			}
		})
	}
}

func TestGenerateTransform_SetsReasoningEffortFromDifficulty(t *testing.T) {
	model := &fakeModel{responses: []string{validTransformJSON}}

	_, err := GenerateTransform(context.Background(), model, transformInputFiles, generation.TaskBugFix, generation.DifficultyMedium)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(model.providerOptions) == 0 {
		t.Fatal("expected at least one call to capture provider options")
	}
	if got := model.providerOptions[0]["reasoning_effort"]; got != "medium" {
		t.Fatalf("expected reasoning_effort %q for medium difficulty, got %q", "medium", got)
	}
}

func TestValidateTransformShape(t *testing.T) {
	sourcePaths := []string{"main.py", "helpers.py"}

	validFiles := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleStarter},
		{Path: "helpers.py", Content: "pass", Role: problems.RoleStarter},
	}

	tests := []struct {
		name      string
		result    transformOutput
		taskTypes generation.TaskTypes
		wantErr   bool
	}{
		{
			name:      "valid shape",
			result:    transformOutput{Sufficient: true, Files: validFiles, ChangedMethods: []string{"add"}},
			taskTypes: generation.TaskBugFix,
			wantErr:   false,
		},
		{
			name:      "insufficient self-report",
			result:    transformOutput{Sufficient: false, Files: nil},
			taskTypes: generation.TaskBugFix,
			wantErr:   true,
		},
		{
			name: "non-starter role",
			result: transformOutput{
				Sufficient: true,
				Files: []problems.ProblemFile{
					{Path: "main.py", Content: "pass", Role: problems.RoleSource},
					{Path: "helpers.py", Content: "pass", Role: problems.RoleStarter},
				},
				ChangedMethods: []string{"add"},
			},
			taskTypes: generation.TaskBugFix,
			wantErr:   true,
		},
		{
			name: "unknown path",
			result: transformOutput{
				Sufficient: true,
				Files: []problems.ProblemFile{
					{Path: "main.py", Content: "pass", Role: problems.RoleStarter},
					{Path: "extra.py", Content: "pass", Role: problems.RoleStarter},
				},
				ChangedMethods: []string{"add"},
			},
			taskTypes: generation.TaskBugFix,
			wantErr:   true,
		},
		{
			name: "duplicate path",
			result: transformOutput{
				Sufficient: true,
				Files: []problems.ProblemFile{
					{Path: "main.py", Content: "pass", Role: problems.RoleStarter},
					{Path: "main.py", Content: "pass", Role: problems.RoleStarter},
				},
				ChangedMethods: []string{"add"},
			},
			taskTypes: generation.TaskBugFix,
			wantErr:   true,
		},
		{
			name: "missing counterpart",
			result: transformOutput{
				Sufficient: true,
				Files: []problems.ProblemFile{
					{Path: "main.py", Content: "pass", Role: problems.RoleStarter},
				},
				ChangedMethods: []string{"add"},
			},
			taskTypes: generation.TaskBugFix,
			wantErr:   true,
		},
		{
			name:      "wrong changed method count for task types",
			result:    transformOutput{Sufficient: true, Files: validFiles, ChangedMethods: []string{"add"}},
			taskTypes: generation.TaskBugFixStubCompletion,
			wantErr:   true,
		},
		{
			name:      "empty changed method name",
			result:    transformOutput{Sufficient: true, Files: validFiles, ChangedMethods: []string{""}},
			taskTypes: generation.TaskBugFix,
			wantErr:   true,
		},
		{
			name:      "duplicate changed method name",
			result:    transformOutput{Sufficient: true, Files: validFiles, ChangedMethods: []string{"add", "add"}},
			taskTypes: generation.TaskBugFixStubCompletion,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTransformShape(tt.result, sourcePaths, tt.taskTypes)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateTransformShape() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
