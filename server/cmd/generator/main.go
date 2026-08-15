package main

import (
	"context"
	"os"
	"path/filepath"

	"time"

	"github.com/osiobomighie/onsite/server/internal/agents"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai/provider/openai"
	"go.uber.org/zap"
)

// generationTimeout bounds one full pipeline run — several LLM calls plus
// two Judge0 submissions polled to completion. Without it, a submission
// stuck in Judge0's queue (or an LLM call that never returns) hangs the
// generator forever: each individual HTTP request has its own timeout, but
// nothing previously bounded the loop of requests as a whole.
const generationTimeout = 15 * time.Minute

func main() {
	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	zap.L().Info("generator starting")

	ctx, cancel := context.WithTimeout(context.Background(), generationTimeout)
	defer cancel()

	pool, err := postgres.NewPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		zap.L().Fatal("failed to connect to database", zap.Error(err))
	}
	defer pool.Close()

	model := openai.Chat("gpt-5.6-terra")
	judge0Client := judge0.NewClient(os.Getenv("JUDGE0_BASE_URL"), os.Getenv("JUDGE0_API_KEY"))
	seed := generation.Sample()

	zap.L().Info("sampled seed",
		zap.String("domain", string(seed.Domain)),
		zap.String("task_types", string(seed.TaskTypes)),
		zap.String("difficulty", string(seed.Difficulty)),
	)

	files, harnessResult, err := agents.GeneratePipeline(ctx, model, judge0Client, seed)
	if err != nil {
		zap.L().Fatal("generation pipeline failed", zap.Error(err))
	}

	if !harnessResult.Passed {
		zap.L().Warn("generated problem failed the QA harness gate", zap.Strings("reasons", harnessResult.Reasons))
		if dumpErr := dumpFiles(files); dumpErr != nil {
			zap.L().Warn("failed to dump rejected generation's files for inspection", zap.Error(dumpErr))
		}
		return
	}
	zap.L().Info("generated problem passed the QA harness gate")

	for _, f := range files {
		zap.L().Info("generated file",
			zap.String("path", f.Path),
			zap.String("role", string(f.Role)),
			zap.Int("content_length", len(f.Content)),
		)
	}
}

// dumpFiles writes a rejected generation's files to a temp directory so the
// actual generated content can be inspected directly rather than
// reconstructed from logs or traces. Debug aid only — nothing reaches the
// corpus on rejection, so this is not a durable artifact.
func dumpFiles(files []problems.ProblemFile) error {
	dir, err := os.MkdirTemp("", "onsite-generator-rejected-*")
	if err != nil {
		return err
	}

	for _, f := range files {
		// Source and starter files share the same Path (same file, two
		// versions) — namespace by role so both survive on disk instead of
		// one silently overwriting the other.
		path := filepath.Join(dir, string(f.Role), filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.Content), 0o644); err != nil {
			return err
		}
	}

	zap.L().Info("dumped rejected generation's files for inspection", zap.String("dir", dir))
	return nil
}
