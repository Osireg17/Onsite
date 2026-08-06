package main

import (
	"context"
	"log"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/zendev-sh/goai/provider/openai"
)

// smokeTestResult is a trivial placeholder schema used to prove the
// GoAI call path works end-to-end. It has no relation to any real
// pipeline stage's output shape.
type smokeTestResult struct {
	Summary    string  `json:"summary"`
	Confidence float64 `json:"confidence"`
}

func main() {
	log.Println("generator starting")

	model := openai.Chat("gpt-5.6-luna")

	result, err := generation.GenerateStructured[smokeTestResult](
		context.Background(),
		model,
		"Summarise what a codebase-orientation coding interview is in one sentence, and give a confidence score between 0 and 1 for how accurate your summary is.",
	)
	if err != nil {
		log.Fatalf("generation smoke test failed: %v", err)
	}

	log.Printf("generation smoke test ok: summary=%q confidence=%.2f", result.Summary, result.Confidence)
}
