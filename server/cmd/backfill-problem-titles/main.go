// Command backfill-problem-titles is a one-off script that fills in the
// title column for problems generated before that field existed (see
// migrations/000005_add_title_to_problems). It reads each such problem's
// already-generated, QA-passed spec file and asks a small dedicated prompt
// for just a title — it does not re-run the reference implementation
// pipeline, which would regenerate the problem itself.
//
// Safe to re-run: it only ever selects rows with title IS NULL, so an
// already-titled row is never touched again, and a row a prior run failed on
// is retried on the next run.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/agents"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/storage"
	"github.com/zendev-sh/goai/provider"
	"github.com/zendev-sh/goai/provider/openai"
	"go.uber.org/zap"
)

func main() {
	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		zap.L().Fatal("failed to connect to database", zap.Error(err))
	}
	defer pool.Close()

	bucket, err := storage.NewClient(ctx,
		os.Getenv("AWS_ENDPOINT_URL"),
		os.Getenv("AWS_DEFAULT_REGION"),
		os.Getenv("AWS_S3_BUCKET_NAME"),
		os.Getenv("AWS_ACCESS_KEY_ID"),
		os.Getenv("AWS_SECRET_ACCESS_KEY"),
	)
	if err != nil {
		zap.L().Fatal("failed to connect to bucket", zap.Error(err))
	}

	model := openai.Chat("gpt-5.6-terra")

	ids, err := problems.ListIDsMissingTitle(ctx, pool)
	if err != nil {
		zap.L().Fatal("failed to list problems missing a title", zap.Error(err))
	}
	zap.L().Info("backfilling problem titles", zap.Int("count", len(ids)))

	var failures int
	for _, id := range ids {
		if err := backfillOne(ctx, pool, bucket, model, id); err != nil {
			zap.L().Error("failed to backfill title", zap.String("problem_id", id.String()), zap.Error(err))
			failures++
			continue
		}
		zap.L().Info("backfilled title", zap.String("problem_id", id.String()))
	}

	if failures > 0 {
		zap.L().Error("backfill finished with failures", zap.Int("failed", failures), zap.Int("total", len(ids)))
		os.Exit(1)
	}
	zap.L().Info("backfill finished", zap.Int("total", len(ids)))
}

// backfillOne titles a single problem: it fetches the problem's spec file
// content from the bucket via its Python variant's manifest, asks the model
// for a title, and writes it. A problem whose spec file is missing or
// corrupted in the bucket fails here and is skipped by the caller rather
// than aborting the whole batch.
func backfillOne(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, model provider.LanguageModel, id uuid.UUID) error {
	variant, err := problems.GetProblemVariant(ctx, pool, id, "python")
	if err != nil {
		return fmt.Errorf("fetching problem variant: %w", err)
	}

	var specKey string
	for _, entry := range variant.Manifest {
		if entry.Role == problems.RoleSpec {
			specKey = entry.ObjectKey
			break
		}
	}
	if specKey == "" {
		return fmt.Errorf("no spec file in manifest")
	}

	specContent, err := bucket.GetObject(ctx, specKey)
	if err != nil {
		return fmt.Errorf("fetching spec file: %w", err)
	}

	title, err := agents.GenerateTitleForSpec(ctx, model, string(specContent))
	if err != nil {
		return fmt.Errorf("generating title: %w", err)
	}

	if err := problems.UpdateTitle(ctx, pool, id, title); err != nil {
		return fmt.Errorf("writing title: %w", err)
	}

	return nil
}
