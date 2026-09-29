package problems

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/storage"
)

// language is the only value problem_language_variants.language may hold in
// v1 (see the CHECK constraint in
// migrations/000003_create_problem_language_variants_table.up.sql).
const language = "python"

// ErrNotFound is returned when a requested resource does not exist.
var ErrNotFound = errors.New("not found")

// ErrUnavailable identifies a stored problem that cannot be used by a candidate.
var ErrUnavailable = errors.New("problem unavailable")

// ManifestEntry is one file's storage pointer within a language variant.
// ObjectKey identifies the object in the bucket; callers use it to fetch
// or construct access URLs for the file's bytes.
type ManifestEntry struct {
	Path      string   `json:"path"`
	Role      FileRole `json:"role"`
	ObjectKey string   `json:"object_key"`
}

// ProblemVariant is a problem together with its language-specific file manifest.
type ProblemVariant struct {
	Problem  Problem
	Language string
	Manifest []ManifestEntry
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
func SaveAccepted(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, seed generation.SeedParams, title string, files []ProblemFile) (uuid.UUID, error) {
	hasStarter := false
	for _, f := range files {
		if !ValidPath(f.Path) {
			return uuid.Nil, fmt.Errorf("problems: invalid file path %q", f.Path)
		}
		if f.Role == RoleStarter {
			hasStarter = true
		}
	}
	if !hasStarter {
		return uuid.Nil, fmt.Errorf("problems: saving accepted problem: %w: no starter file", ErrUnavailable)
	}

	problemID := uuid.New()

	manifest := make([]ManifestEntry, 0, len(files))
	uploadedKeys := make([]string, 0, len(files))

	for _, f := range files {
		key := objectKey(problemID, f.Role, f.Path)

		if err := bucket.Upload(ctx, key, []byte(f.Content)); err != nil {
			bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
			return uuid.Nil, fmt.Errorf("problems: uploading files: %w", err)
		}
		uploadedKeys = append(uploadedKeys, key)
		manifest = append(manifest, ManifestEntry{Path: f.Path, Role: f.Role, ObjectKey: key})
	}

	if err := insertProblem(ctx, pool, problemID, seed, title, manifest); err != nil {
		bucket.Delete(ctx, uploadedKeys) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
		return uuid.Nil, fmt.Errorf("problems: saving problem: %w", err)
	}

	return problemID, nil
}

// Problem is one row from the problems table, returned by list queries.
// Title is COALESCE'd to "" in the queries below rather than scanned as
// sql.NullString, since a not-yet-backfilled row (see
// migrations/000005_add_title_to_problems) is the only time it's empty, and
// every caller already treats an empty string as "no title yet".
type Problem struct {
	ID         uuid.UUID `json:"id" format:"uuid"`
	Domain     string    `json:"domain"`
	TaskTypes  string    `json:"task_types"`
	Difficulty string    `json:"difficulty"`
	Title      string    `json:"title"`
	CreatedAt  time.Time `json:"created_at"`
	Solved     bool      `json:"solved"`
}

// ListParams controls which problems ListProblems returns and how they are
// paged. Nil filter fields match all values for that dimension.
type ListParams struct {
	Difficulty *string // nil = all difficulties
	Domain     *string // nil = all domains
	Limit      int     // must be > 0 and <= 100
	Offset     int     // must be >= 0
	UserID     string  // the requesting user, used to derive Problem.Solved
}

const solvedColumn = `EXISTS (
		SELECT 1 FROM submissions s
		WHERE s.problem_id = problems.id AND s.user_id = $5 AND s.passed
	) AS solved`

// Preconditions:
//   - params.Limit > 0
//   - params.Offset >= 0
//
// Signals:
//   - DB error → error wrapping the cause
func ListProblems(ctx context.Context, pool *pgxpool.Pool, params ListParams) ([]Problem, int, error) {
	const filterClause = ` WHERE ($1::text IS NULL OR difficulty = $1) AND ($2::text IS NULL OR domain = $2)`

	var total int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM problems`+filterClause,
		params.Difficulty, params.Domain,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("listing problems: counting: %w", err)
	}

	rows, err := pool.Query(ctx,
		`SELECT id, domain, task_types, difficulty, COALESCE(title, ''), created_at, `+solvedColumn+
			` FROM problems`+filterClause+
			` ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4`,
		params.Difficulty, params.Domain, params.Limit, params.Offset, params.UserID,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("listing problems: querying: %w", err)
	}
	defer rows.Close()

	result := []Problem{}
	for rows.Next() {
		var p Problem
		if err := rows.Scan(&p.ID, &p.Domain, &p.TaskTypes, &p.Difficulty, &p.Title, &p.CreatedAt, &p.Solved); err != nil {
			return nil, 0, fmt.Errorf("listing problems: scanning row: %w", err)
		}
		result = append(result, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("listing problems: iterating rows: %w", err)
	}

	return result, total, nil
}

// GetProblemVariant fetches a single problem and its language-specific file
// manifest. The manifest contains the storage object key for each file;
// callers use those keys to retrieve file content from the bucket.
//
// Signals:
//   - No problem with id exists, or no variant exists for language → ErrNotFound
//   - DB error → error wrapping the cause
func GetProblemVariant(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, language string) (*ProblemVariant, error) {
	var p Problem
	var lang string
	var manifestJSON []byte

	err := pool.QueryRow(ctx, `
		SELECT p.id, p.domain, p.task_types, p.difficulty, COALESCE(p.title, ''), p.created_at,
		       plv.language, plv.file_manifest
		FROM problems p
		JOIN problem_language_variants plv ON plv.problem_id = p.id
		WHERE p.id = $1 AND plv.language = $2
	`, id, language).Scan(&p.ID, &p.Domain, &p.TaskTypes, &p.Difficulty, &p.Title, &p.CreatedAt, &lang, &manifestJSON)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("getting problem variant: %w", err)
	}

	var manifest []ManifestEntry
	if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
		return nil, fmt.Errorf("parsing file manifest: %w", err)
	}
	if err := validateManifest(manifest); err != nil {
		return nil, err
	}

	return &ProblemVariant{Problem: p, Language: lang, Manifest: manifest}, nil
}

func validateManifest(manifest []ManifestEntry) error {
	for _, entry := range manifest {
		if entry.Role == RoleStarter {
			return nil
		}
	}
	return fmt.Errorf("%w: no starter file", ErrUnavailable)
}

// ListIDsMissingTitle returns the id of every problem with a NULL title —
// rows created before the title column existed. Used by the one-off backfill
// command; the generation pipeline itself never produces a row with a NULL
// title, so this only ever finds pre-existing rows.
func ListIDsMissingTitle(ctx context.Context, pool *pgxpool.Pool) ([]uuid.UUID, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM problems WHERE title IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("listing problems missing a title: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("listing problems missing a title: scanning row: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing problems missing a title: iterating rows: %w", err)
	}

	return ids, nil
}

// UpdateTitle sets a problem's title. Used by the one-off backfill command to
// fill in rows created before the title column existed.
func UpdateTitle(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, title string) error {
	if _, err := pool.Exec(ctx, `UPDATE problems SET title = $1 WHERE id = $2`, title, id); err != nil {
		return fmt.Errorf("updating problem title: %w", err)
	}
	return nil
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
func insertProblem(ctx context.Context, pool *pgxpool.Pool, problemID uuid.UUID, seed generation.SeedParams, title string, manifest []ManifestEntry) error {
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
		`INSERT INTO problems (id, domain, task_types, difficulty, title) VALUES ($1, $2, $3, $4, $5)`,
		problemID, string(seed.Domain), string(seed.TaskTypes), string(seed.Difficulty), title,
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
