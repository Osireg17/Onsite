package agents

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
)

// fakeModel returns Text from responses in order, one per call. Extra calls
// beyond len(responses) reuse the last response. If apiErr is set, every
// call returns it instead of a response.
//
// Guarded by mu because GeneratePipeline calls the model concurrently from
// multiple goroutines (transform and test-suite generation run in
// parallel). transformResponses/testSuiteResponses give each of those
// branches its own deterministic response sequence, keyed by system prompt,
// independent of goroutine scheduling order — mirroring how
// consistencyResponses already isolates the nested consistency check.
type fakeModel struct {
	responses            []string
	consistencyResponses []string
	consistencyIndex     int
	transformResponses   []string
	transformIndex       int
	testSuiteResponses   []string
	testSuiteIndex       int
	problemResponses     []string
	problemIndex         int
	verifyResponses      []string
	verifyIndex          int
	apiErr               *goai.APIError
	prompts              []string
	providerOptions      []map[string]any
	mu                   sync.Mutex
}

func (f *fakeModel) ModelID() string { return "fake-model" }

func (f *fakeModel) DoGenerate(_ context.Context, params provider.GenerateParams) (*provider.GenerateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.prompts = append(f.prompts, lastUserMessageText(params))
	f.providerOptions = append(f.providerOptions, params.ProviderOptions)

	if f.apiErr != nil {
		return nil, f.apiErr
	}
	if params.System == consistencyAgentSystemPrompt {
		response := `{"passed":true,"mismatches":[]}`
		if len(f.consistencyResponses) > 0 {
			idx := f.consistencyIndex
			if idx >= len(f.consistencyResponses) {
				idx = len(f.consistencyResponses) - 1
			}
			response = f.consistencyResponses[idx]
			f.consistencyIndex++
		}
		return &provider.GenerateResult{Text: response, FinishReason: provider.FinishStop}, nil
	}
	if params.System == transformAgentSystemPrompt && len(f.transformResponses) > 0 {
		idx := f.transformIndex
		if idx >= len(f.transformResponses) {
			idx = len(f.transformResponses) - 1
		}
		f.transformIndex++
		return &provider.GenerateResult{Text: f.transformResponses[idx], FinishReason: provider.FinishStop}, nil
	}
	if params.System == testSuiteAgentSystemPrompt && len(f.testSuiteResponses) > 0 {
		idx := f.testSuiteIndex
		if idx >= len(f.testSuiteResponses) {
			idx = len(f.testSuiteResponses) - 1
		}
		f.testSuiteIndex++
		return &provider.GenerateResult{Text: f.testSuiteResponses[idx], FinishReason: provider.FinishStop}, nil
	}

	if params.System == problemVerifyAgentSystemPrompt {
		response := `{"passed":true,"mismatches":[]}`
		if len(f.verifyResponses) > 0 {
			idx := f.verifyIndex
			if idx >= len(f.verifyResponses) {
				idx = len(f.verifyResponses) - 1
			}
			response = f.verifyResponses[idx]
			f.verifyIndex++
		}
		return &provider.GenerateResult{Text: response, FinishReason: provider.FinishStop}, nil
	}
	if params.System == problemAgentSystemPrompt && len(f.problemResponses) > 0 {
		idx := f.problemIndex
		if idx >= len(f.problemResponses) {
			idx = len(f.problemResponses) - 1
		}
		f.problemIndex++
		return &provider.GenerateResult{Text: f.problemResponses[idx], FinishReason: provider.FinishStop}, nil
	}

	idx := len(f.prompts) - 1
	if idx >= len(f.responses) {
		idx = len(f.responses) - 1
	}
	return &provider.GenerateResult{
		Text:         f.responses[idx],
		FinishReason: provider.FinishStop,
	}, nil
}

func (f *fakeModel) DoStream(_ context.Context, _ provider.GenerateParams) (*provider.StreamResult, error) {
	return nil, errors.New("streaming not supported by fakeModel")
}

// lastUserMessageText returns the text of the last message with
// provider.RoleUser, rather than assuming the array's last element is the
// user prompt — GenerateObject may append other roles depending on
// provider/options.
func lastUserMessageText(params provider.GenerateParams) string {
	for _, msg := range slices.Backward(params.Messages) {
		if msg.Role != provider.RoleUser {
			continue
		}
		var sb strings.Builder
		for _, part := range msg.Content {
			if part.Type == provider.PartText {
				sb.WriteString(part.Text)
			}
		}
		return sb.String()
	}
	return ""
}

var testSeed = generation.SeedParams{
	Domain:     generation.DomainFintech,
	TaskTypes:  generation.TaskBugFix,
	Difficulty: generation.DifficultyEasy,
}

const validReferenceJSON = `{"title":"Rate Limiter Token Bucket","files":[
	{"path":"main.py","content":"def add(a, b):\n    return a + b\n","role":"source"},
	{"path":"README.md","content":"# Spec\n","role":"spec"}
]}`

func TestGenerateReference_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{responses: []string{validReferenceJSON}}

	result, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(result.Files))
	}
	if result.Title != "Rate Limiter Token Bucket" {
		t.Fatalf("expected title to be propagated, got %q", result.Title)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
}

func TestGenerateReference_RetriesOnMissingSourceFile(t *testing.T) {
	noSourceJSON := `{"title":"A Title","files":[{"path":"README.md","content":"# Spec\n","role":"spec"}]}`

	model := &fakeModel{responses: []string{noSourceJSON, validReferenceJSON}}

	result, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(result.Files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(result.Files))
	}
	if len(model.prompts) != 3 {
		t.Fatalf("expected exactly 3 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "did not satisfy the required shape") {
		t.Fatalf("expected retry prompt to include shape-repair instructions, got %q", model.prompts[1])
	}
}

func TestGenerateReference_RetriesOnEmptyTitle(t *testing.T) {
	noTitleJSON := `{"title":"","files":[
		{"path":"main.py","content":"pass\n","role":"source"},
		{"path":"README.md","content":"# Spec\n","role":"spec"}
	]}`

	model := &fakeModel{responses: []string{noTitleJSON, validReferenceJSON}}

	result, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if result.Title == "" {
		t.Fatal("expected the repaired result to carry a non-empty title")
	}
	if len(model.prompts) != 3 {
		t.Fatalf("expected exactly 3 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "non-empty title") {
		t.Fatalf("expected retry prompt to call out the missing title, got %q", model.prompts[1])
	}
}

func TestGenerateReference_RetriesOnMissingSpecFile(t *testing.T) {
	noSpecJSON := `{"title":"A Title","files":[{"path":"main.py","content":"pass\n","role":"source"}]}`

	model := &fakeModel{responses: []string{noSpecJSON, validReferenceJSON}}

	_, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 3 {
		t.Fatalf("expected exactly 3 calls, got %d", len(model.prompts))
	}
}

func TestGenerateReference_RetriesOnDuplicatePaths(t *testing.T) {
	duplicatePathJSON := `{"files":[
		{"path":"main.py","content":"pass\n","role":"source"},
		{"path":"main.py","content":"pass\n","role":"spec"}
	]}`

	model := &fakeModel{responses: []string{duplicatePathJSON, validReferenceJSON}}

	_, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 3 {
		t.Fatalf("expected exactly 3 calls, got %d", len(model.prompts))
	}
}

func TestGenerateReference_RepairPromptDoesNotCompoundAcrossRetries(t *testing.T) {
	noSourceJSON := `{"files":[{"path":"README.md","content":"# Spec\n","role":"spec"}]}`
	noSpecJSON := `{"files":[{"path":"main.py","content":"pass\n","role":"source"}]}`

	model := &fakeModel{responses: []string{noSourceJSON, noSpecJSON, validReferenceJSON}}

	_, err := GenerateReference(context.Background(), model, testSeed)
	if err != nil {
		t.Fatalf("expected no error after two shape-repair retries, got %v", err)
	}
	if len(model.prompts) != 4 {
		t.Fatalf("expected exactly 4 calls, got %d", len(model.prompts))
	}

	thirdPrompt := model.prompts[2]
	if !strings.Contains(thirdPrompt, "did not satisfy the required shape") {
		t.Fatalf("expected the third call's prompt to include repair instructions, got %q", thirdPrompt)
	}
	if strings.Count(thirdPrompt, "did not satisfy the required shape") != 1 {
		t.Fatalf("expected repair instructions to appear exactly once (not nested from prior attempts), got %q", thirdPrompt)
	}
	if !strings.Contains(thirdPrompt, string(problems.RoleSpec)) {
		t.Fatalf("expected the third call's prompt to reflect the second attempt's error (missing %q), got %q", problems.RoleSpec, thirdPrompt)
	}
}

func TestGenerateReference_GivesUpAfterMaxShapeRetries(t *testing.T) {
	noSourceJSON := `{"files":[{"path":"README.md","content":"# Spec\n","role":"spec"}]}`

	model := &fakeModel{responses: []string{noSourceJSON}}

	_, err := GenerateReference(context.Background(), model, testSeed)
	if err == nil {
		t.Fatal("expected an error after exhausting shape retries, got nil")
	}
	if !strings.Contains(err.Error(), "gave up producing a valid reference implementation after 3 attempts") {
		t.Fatalf("expected exhaustion error message, got %q", err.Error())
	}
	if len(model.prompts) != maxShapeRetries {
		t.Fatalf("expected exactly %d calls, got %d", maxShapeRetries, len(model.prompts))
	}
}

func TestGenerateReference_PropagatesGenerateStructuredErrorImmediately(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, err := GenerateReference(context.Background(), model, testSeed)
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

func TestBuildPrompt_IncludesComplexityGuidance(t *testing.T) {
	seed := generation.SeedParams{
		Domain:     generation.DomainFintech,
		TaskTypes:  generation.TaskBugFix,
		Difficulty: generation.DifficultyHard,
	}

	prompt := buildPrompt(seed)
	if !strings.Contains(prompt, complexityGuidance(generation.DifficultyHard)) {
		t.Fatalf("expected the prompt to include hard-tier complexity guidance, got %q", prompt)
	}
}

func TestComplexityGuidance(t *testing.T) {
	difficulties := []generation.Difficulty{
		generation.DifficultyEasy,
		generation.DifficultyMedium,
		generation.DifficultyHard,
	}

	seen := make(map[string]bool, len(difficulties))
	for _, difficulty := range difficulties {
		guidance := complexityGuidance(difficulty)
		if guidance == "" {
			t.Fatalf("expected non-empty guidance for difficulty %q", difficulty)
		}
		if seen[guidance] {
			t.Fatalf("expected distinct guidance per difficulty tier, got a repeat at %q: %q", difficulty, guidance)
		}
		seen[guidance] = true
	}
}

func TestGenerateReference_SetsReasoningEffortFromDifficulty(t *testing.T) {
	model := &fakeModel{responses: []string{validReferenceJSON}}
	seed := generation.SeedParams{
		Domain:     generation.DomainFintech,
		TaskTypes:  generation.TaskBugFix,
		Difficulty: generation.DifficultyHard,
	}

	if _, err := GenerateReference(context.Background(), model, seed); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(model.providerOptions) == 0 {
		t.Fatal("expected at least one call to capture provider options")
	}
	if got := model.providerOptions[0]["reasoning_effort"]; got != "high" {
		t.Fatalf("expected reasoning_effort %q for hard difficulty, got %q", "high", got)
	}
}

func TestValidateShape(t *testing.T) {
	validFiles := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleSource},
		{Path: "README.md", Content: "# Spec", Role: problems.RoleSpec},
	}

	tests := []struct {
		name    string
		files   []problems.ProblemFile
		title   string
		wantErr bool
	}{
		{
			name:    "valid shape",
			files:   validFiles,
			title:   "Rate Limiter Token Bucket",
			wantErr: false,
		},
		{
			name:    "no files",
			files:   nil,
			title:   "A Title",
			wantErr: true,
		},
		{
			name: "no source file",
			files: []problems.ProblemFile{
				{Path: "README.md", Content: "# Spec", Role: problems.RoleSpec},
			},
			title:   "A Title",
			wantErr: true,
		},
		{
			name: "no spec file",
			files: []problems.ProblemFile{
				{Path: "main.py", Content: "pass", Role: problems.RoleSource},
			},
			title:   "A Title",
			wantErr: true,
		},
		{
			name: "two spec files",
			files: []problems.ProblemFile{
				{Path: "main.py", Content: "pass", Role: problems.RoleSource},
				{Path: "README.md", Content: "# Spec", Role: problems.RoleSpec},
				{Path: "SPEC.md", Content: "# Spec 2", Role: problems.RoleSpec},
			},
			title:   "A Title",
			wantErr: true,
		},
		{
			name: "duplicate paths",
			files: []problems.ProblemFile{
				{Path: "main.py", Content: "pass", Role: problems.RoleSource},
				{Path: "main.py", Content: "# Spec", Role: problems.RoleSpec},
			},
			title:   "A Title",
			wantErr: true,
		},
		{
			name:    "empty title",
			files:   validFiles,
			title:   "",
			wantErr: true,
		},
		{
			name:    "whitespace-only title",
			files:   validFiles,
			title:   "   \t\n",
			wantErr: true,
		},
		{
			name:    "title over max length",
			files:   validFiles,
			title:   strings.Repeat("a", maxTitleLength+1),
			wantErr: true,
		},
		{
			name:    "title at max length",
			files:   validFiles,
			title:   strings.Repeat("a", maxTitleLength),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateShape(tt.files, tt.title)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateShape() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
