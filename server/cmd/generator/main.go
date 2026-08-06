package main

import (
	"context"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/zendev-sh/goai/provider/openai"
	"go.uber.org/zap"
)

// smokeTestResult is a trivial placeholder schema used to prove the
// GoAI call path works end-to-end. It has no relation to any real
// pipeline stage's output shape.
type smokeTestResult struct {
	Summary    string  `json:"summary"`
	Confidence float64 `json:"confidence"`
}

func main() {
	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	zap.L().Info("generator starting")

	model := openai.Chat("gpt-5.6-luna")

	result, err := generation.GenerateStructured[smokeTestResult](
		context.Background(),
		model,
		"Summarise what a codebase-orientation coding interview is in one sentence, and give a confidence score between 0 and 1 for how accurate your summary is.",
	)
	if err != nil {
		zap.L().Fatal("generation smoke test failed", zap.Error(err))
	}

	zap.L().Info("generation smoke test ok",
		zap.String("summary", result.Summary),
		zap.Float64("confidence", result.Confidence),
	)
}
