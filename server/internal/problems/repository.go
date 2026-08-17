package problems

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/storage"
)

// language is the only value problem_language_variants.language may hold in
// v1 (see the CHECK constraint in
// migrations/000003_create_problem_language_variants_table.up.sql).
const language = "python"

// fileManifestEntry is one file's pointer data, as stored in
// problem_language_variants.file_manifest. ObjectKey lets a caller construct
// a presigned GET against the bucket without any other lookup.
type fileManifestEntry struct {
	Path      string   `json:"path"`
	Role      FileRole `json:"role"`
	ObjectKey string   `json:"object_key"`
}

// SaveAccepted persists a generated problem that has already passed the QA
// harness gate: it uploads every file to the bucket, then inserts the
// problems and problem_language_variants rows in a single transaction.
// Callers must only invoke this for an accepted problem — a rejected
// generation gets no row anywhere (see project architecture notes); this
// function does not check pass/fail itself.
//
// On any failure, whatever was already uploaded to the bucket for this
// problem is rolled back (best-effort — see storage.Client.Delete), so a
// caller retrying with a fresh seed never leaves partial bucket state behind
// under this problem's id.
//
// Preconditions:
//   - Every f in files has a unique (Path, Role) pair.
//
// Signals:
//   - Any f.Path fails problems.ValidPath → error, no upload attempted.
//   - Bucket upload failure → error, uploaded files rolled back.
//   - Postgres transaction failure → error, uploaded files rolled back.
func SaveAccepted(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, seed generation.SeedParams, files []ProblemFile) (uuid.UUID, error) {
	for _, f := range files {
		if !ValidPath(f.Path) {
			return uuid.Nil, fmt.Errorf("problems: invalid file path %q", f.Path)
		}
	}

	problemID := uuid.New()

	manifest := make([]fileManifestEntry, 0, len(files))
	uploadedKeys := make([]string, 0, len(files))

	for _, f := range files {
		key := objectKey(problemID, f.Role, f.Path)

		if err := bucket.Upload(ctx, key, []byte(f.Content)); err != nil {
			bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
			return uuid.Nil, fmt.Errorf("problems: uploading files: %w", err)
		}
		uploadedKeys = append(uploadedKeys, key)
		manifest = append(manifest, fileManifestEntry{Path: f.Path, Role: f.Role, ObjectKey: key})
	}

	if err := insertProblem(ctx, pool, problemID, seed, manifest); err != nil {
		bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
		return uuid.Nil, fmt.Errorf("problems: saving problem: %w", err)
	}

	return problemID, nil
}

// objectKey builds the bucket key a problem's file is stored under.
// Namespacing by role, not just path, is required because a file's Path is
// stable across roles (e.g. the same "main.py" exists as both source and
// starter) — role disambiguates what would otherwise be a collision.
func objectKey(problemID uuid.UUID, role FileRole, path string) string {
	return fmt.Sprintf("%s/%s/%s", problemID, role, path)
}

// insertProblem writes the problems and problem_language_variants rows in a
// single transaction: either both commit, or neither does. A problems row
// existing without a matching variant would be as broken as a variant
// pointing at bucket objects that don't exist — one no row anywhere.
func insertProblem(ctx context.Context, pool *pgxpool.Pool, problemID uuid.UUID, seed generation.SeedParams, manifest []fileManifestEntry) error {
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("marshaling file manifest: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once Commit succeeds

	_, err = tx.Exec(ctx,
		`INSERT INTO problems (id, domain, task_types, difficulty) VALUES ($1, $2, $3, $4)`,
		problemID, string(seed.Domain), string(seed.TaskTypes), string(seed.Difficulty),
	)
	if err != nil {
		return fmt.Errorf("inserting problem: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO problem_language_variants (id, problem_id, language, file_manifest) VALUES ($1, $2, $3, $4)`,
		uuid.New(), problemID, language, manifestJSON,
	)
	if err != nil {
		return fmt.Errorf("inserting problem language variant: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	return nil
}
