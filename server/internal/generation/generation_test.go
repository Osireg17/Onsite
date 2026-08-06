package generation

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
)

type testResult struct {
	Summary string `json:"summary"`
}

// fakeModel returns Text from responses in order, one per call. Extra calls
// beyond len(responses) reuse the last response. If authErr is set, every
// call returns it instead of a response, simulating a rejected API key.
type fakeModel struct {
	responses []string
	authErr   *goai.APIError
	prompts   []string
}

func (f *fakeModel) ModelID() string { return "fake-model" }

func (f *fakeModel) DoGenerate(_ context.Context, params provider.GenerateParams) (*provider.GenerateResult, error) {
	f.prompts = append(f.prompts, lastUserMessageText(params))

	if f.authErr != nil {
		return nil, f.authErr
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

func lastUserMessageText(params provider.GenerateParams) string {
	if len(params.Messages) == 0 {
		return ""
	}
	msg := params.Messages[len(params.Messages)-1]
	var sb strings.Builder
	for _, part := range msg.Content {
		if part.Type == provider.PartText {
			sb.WriteString(part.Text)
		}
	}
	return sb.String()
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
		authErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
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
