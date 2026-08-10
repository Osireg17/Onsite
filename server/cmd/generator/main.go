package main

import (
	"context"

	"github.com/osiobomighie/onsite/server/internal/agents"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/zendev-sh/goai/provider/openai"
	"go.uber.org/zap"
)

func main() {
	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	zap.L().Info("generator starting")

	model := openai.Chat("gpt-5.6-luna")
	seed := generation.Sample()

	zap.L().Info("sampled seed",
		zap.String("domain", string(seed.Domain)),
		zap.String("task_types", string(seed.TaskTypes)),
		zap.String("difficulty", string(seed.Difficulty)),
	)

	files, err := agents.GenerateReference(context.Background(), model, seed)
	if err != nil {
		zap.L().Fatal("reference implementation generation failed", zap.Error(err))
	}

	files, err = agents.GenerateTransform(context.Background(), model, files, seed.TaskTypes)
	if err != nil {
		zap.L().Fatal("transform generation failed", zap.Error(err))
	}

	files, err = agents.GenerateTestSuite(context.Background(), model, files)
	if err != nil {
		zap.L().Fatal("test suite generation failed", zap.Error(err))
	}

	for _, f := range files {
		zap.L().Info("generated file",
			zap.String("path", f.Path),
			zap.String("role", string(f.Role)),
			zap.Int("content_length", len(f.Content)),
		)
	}
}
