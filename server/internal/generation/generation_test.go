package generation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
)

type testResult struct {
	Summary string `json:"summary"`
}

func TestReasoningEffortForDifficulty(t *testing.T) {
	tests := []struct {
		difficulty Difficulty
		want       string
	}{
		{DifficultyEasy, "low"},
		{DifficultyMedium, "medium"},
		{DifficultyHard, "high"},
	}

	for _, tt := range tests {
		t.Run(string(tt.difficulty), func(t *testing.T) {
			if got := ReasoningEffortForDifficulty(tt.difficulty); got != tt.want {
				t.Fatalf("ReasoningEffortForDifficulty(%q) = %q, want %q", tt.difficulty, got, tt.want)
			}
		})
	}
}

// fakeModel returns Text from responses in order, one per call. Extra calls
// beyond len(responses) reuse the last response. If apiErr is set, every
// call returns it instead of a response, simulating a rejected API key or
// other provider-level failure (e.g. rate limit).
type fakeModel struct {
	responses   []string
	apiErr      *goai.APIError
	overflowErr *goai.ContextOverflowError
	prompts     []string
}

func (f *fakeModel) ModelID() string { return "fake-model" }

func (f *fakeModel) DoGenerate(_ context.Context, params provider.GenerateParams) (*provider.GenerateResult, error) {
	f.prompts = append(f.prompts, lastUserMessageText(params))

	if f.apiErr != nil {
		return nil, f.apiErr
	}
	if f.overflowErr != nil {
		return nil, f.overflowErr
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

func TestGenerateStructured_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{responses: []string{`{"summary":"ok"}`}}

	got, err := GenerateStructured[testResult](context.Background(), model, "summarize this")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.Summary != "ok" {
		t.Fatalf("expected summary %q, got %q", "ok", got.Summary)
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call, got %d", len(model.prompts))
	}
}

func TestGenerateStructured_RecoversAfterMalformedJSON(t *testing.T) {
	model := &fakeModel{
		responses: []string{
			`not json at all`,
			`{"summary":"recovered"}`,
		},
	}

	got, err := GenerateStructured[testResult](context.Background(), model, "summarize this")
	if err != nil {
		t.Fatalf("expected no error after recovery, got %v", err)
	}
	if got.Summary != "recovered" {
		t.Fatalf("expected summary %q, got %q", "recovered", got.Summary)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "could not be parsed") {
		t.Fatalf("expected retry prompt to include repair instructions, got %q", model.prompts[1])
	}
	if !strings.Contains(model.prompts[1], "summarize this") {
		t.Fatalf("expected retry prompt to still include the original prompt, got %q", model.prompts[1])
	}
}

func TestGenerateStructured_GivesUpAfterMaxAttempts(t *testing.T) {
	model := &fakeModel{responses: []string{`not json`, `still not json`, `nope`}}

	_, err := GenerateStructured[testResult](context.Background(), model, "summarize this")
	if err == nil {
		t.Fatal("expected an error after exhausting retries, got nil")
	}
	if !strings.Contains(err.Error(), "gave up after 3 attempts") {
		t.Fatalf("expected exhaustion error message, got %q", err.Error())
	}
	if len(model.prompts) != maxRepairAttempts {
		t.Fatalf("expected exactly %d calls, got %d", maxRepairAttempts, len(model.prompts))
	}
}

func TestGenerateStructured_FailsFastOnInvalidAPIKey(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, err := GenerateStructured[testResult](context.Background(), model, "summarize this")
	if err == nil {
		t.Fatal("expected an error for invalid API key, got nil")
	}
	if !strings.Contains(err.Error(), "invalid or missing API key") {
		t.Fatalf("expected invalid API key error message, got %q", err.Error())
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call (no retries on auth failure), got %d", len(model.prompts))
	}
}

func TestGenerateStructured_FailsFastOnNon401APIError(t *testing.T) {
	// IsRetryable: false so GoAI's own internal WithMaxRetries (default 2,
	// separate from our repair loop) doesn't also retry this and inflate
	// the call count we're asserting on below.
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "bad request", StatusCode: 400, IsRetryable: false},
	}

	_, err := GenerateStructured[testResult](context.Background(), model, "summarize this")
	if err == nil {
		t.Fatal("expected an error for a non-401 APIError, got nil")
	}
	if !strings.Contains(err.Error(), "provider request failed") {
		t.Fatalf("expected provider request failed error message, got %q", err.Error())
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call — our repair loop must not retry an APIError a second time on top of GoAI's own internal retries, got %d calls", len(model.prompts))
	}
}

func TestGenerateStructured_FailsFastOnContextOverflow(t *testing.T) {
	model := &fakeModel{
		overflowErr: &goai.ContextOverflowError{Message: "prompt too long"},
	}

	_, err := GenerateStructured[testResult](context.Background(), model, "summarize this")
	if err == nil {
		t.Fatal("expected an error for context overflow, got nil")
	}
	if !strings.Contains(err.Error(), "exceeded model context window") {
		t.Fatalf("expected context-overflow error message, got %q", err.Error())
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call — context overflow must not be retried with a repair prompt, got %d calls", len(model.prompts))
	}
}

func TestGenerateStructured_ReturnsImmediatelyOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	model := &fakeModel{responses: []string{`not json, and never will be`}}

	_, err := GenerateStructured[testResult](ctx, model, "summarize this")
	if err == nil {
		t.Fatal("expected an error for a cancelled context, got nil")
	}
	if !strings.Contains(err.Error(), "context ended before completion") {
		t.Fatalf("expected context-ended error message, got %q", err.Error())
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call — a cancelled context must not be retried, got %d calls", len(model.prompts))
	}
}
