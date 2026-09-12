package agents

import (
	"context"
	"strings"
	"testing"
)

func TestGenerateTitleForSpec_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{responses: []string{`{"title":"Rate Limiter Token Bucket"}`}}

	title, err := GenerateTitleForSpec(context.Background(), model, "# Spec\n\n`allow(key: str) -> bool`\n")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if title != "Rate Limiter Token Bucket" {
		t.Fatalf("expected the model's title, got %q", title)
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[0], "allow(key: str) -> bool") {
		t.Fatalf("expected the spec content in the prompt, got %q", model.prompts[0])
	}
}

func TestGenerateTitleForSpec_RetriesOnEmptyTitle(t *testing.T) {
	model := &fakeModel{responses: []string{`{"title":""}`, `{"title":"LRU Cache with TTL Eviction"}`}}

	title, err := GenerateTitleForSpec(context.Background(), model, "# Spec\n")
	if err != nil {
		t.Fatalf("expected no error after retry, got %v", err)
	}
	if title != "LRU Cache with TTL Eviction" {
		t.Fatalf("expected the retried title, got %q", title)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
}

func TestGenerateTitleForSpec_RetriesOnOverLongTitle(t *testing.T) {
	tooLong := `{"title":"` + strings.Repeat("a", maxTitleLength+1) + `"}`
	model := &fakeModel{responses: []string{tooLong, `{"title":"A Short Title"}`}}

	title, err := GenerateTitleForSpec(context.Background(), model, "# Spec\n")
	if err != nil {
		t.Fatalf("expected no error after retry, got %v", err)
	}
	if title != "A Short Title" {
		t.Fatalf("expected the retried title, got %q", title)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
}

func TestGenerateTitleForSpec_GivesUpAfterMaxShapeRetries(t *testing.T) {
	model := &fakeModel{responses: []string{`{"title":""}`}}

	_, err := GenerateTitleForSpec(context.Background(), model, "# Spec\n")
	if err == nil {
		t.Fatal("expected an error after exhausting shape retries, got nil")
	}
	if !strings.Contains(err.Error(), "gave up producing a valid title after 3 attempts") {
		t.Fatalf("expected exhaustion error message, got %q", err.Error())
	}
	if len(model.prompts) != maxShapeRetries {
		t.Fatalf("expected exactly %d calls, got %d", maxShapeRetries, len(model.prompts))
	}
}
