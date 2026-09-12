//go:build integration

// Integration tests for Save and Submit — require a real Postgres database.
// The bucket is still faked (see submissions_test.go's newFakeBucket), since
// only the DB write/rollback interaction is what needs a real transactional
// backend to verify honestly.
//
// Run with:
//
//	DATABASE_URL=... go test -tags=integration ./internal/submissions/... -v
package submissions

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

func newTestPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping submissions integration tests")
	}
	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connecting to test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

// insertTestProblemWithVariant seeds a problems row and a matching
// problem_language_variants row for the given manifest, registering cleanup
// for the problem row (problem_language_variants.problem_id cascades).
func insertTestProblemWithVariant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, manifest []problems.ManifestEntry) uuid.UUID {
	t.Helper()
	problemID := uuid.New()

	_, err := pool.Exec(ctx,
		`INSERT INTO problems (id, domain, task_types, difficulty) VALUES ($1, $2, $3, $4)`,
		problemID, "fintech", "bug-fix", "easy",
	)
	if err != nil {
		t.Fatalf("inserting test problem: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM problems WHERE id = $1`, problemID)
	})

	if manifest == nil {
		manifest = []problems.ManifestEntry{}
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshaling manifest: %v", err)
	}
	_, err = pool.Exec(ctx,
		`INSERT INTO problem_language_variants (id, problem_id, language, file_manifest) VALUES ($1, $2, $3, $4)`,
		uuid.New(), problemID, "python", manifestJSON,
	)
	if err != nil {
		t.Fatalf("inserting test problem variant: %v", err)
	}

	return problemID
}

func TestSave_InsertsRowAndUploadsFiles(t *testing.T) {
	pool, ctx := newTestPool(t)
	problemID := insertTestProblemWithVariant(t, ctx, pool, nil)

	objects := map[string][]byte{}
	bucket := newFakeBucket(t, objects)
	submitted := []CandidateFile{{Path: "main.py", Content: "candidate code"}}
	result := GradeResult{Status: statusAccepted, Passed: true, Cases: []TestCaseResult{{TestID: "t", Passed: true}}}

	id, createdAt, err := Save(ctx, pool, bucket, "user_123", problemID, submitted, result)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if createdAt.IsZero() {
		t.Error("expected a non-zero created_at")
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM submissions WHERE id = $1`, id) })

	var userID string
	var passed bool
	err = pool.QueryRow(ctx, `SELECT user_id, passed FROM submissions WHERE id = $1`, id).Scan(&userID, &passed)
	if err != nil {
		t.Fatalf("querying inserted submission: %v", err)
	}
	if userID != "user_123" {
		t.Errorf("expected user_id=user_123, got %q", userID)
	}
	if !passed {
		t.Error("expected passed=true")
	}

	if len(objects) != 1 {
		t.Fatalf("expected exactly 1 uploaded object, got %d: %v", len(objects), objects)
	}
	for key, content := range objects {
		if string(content) != "candidate code" {
			t.Errorf("expected uploaded object %q to hold candidate content, got %q", key, content)
		}
	}
}

func TestSave_RollsBackBucketUploadOnDBFailure(t *testing.T) {
	pool, ctx := newTestPool(t)
	objects := map[string][]byte{}
	bucket := newFakeBucket(t, objects)
	submitted := []CandidateFile{{Path: "main.py", Content: "candidate code"}}
	result := GradeResult{Status: statusAccepted, Passed: true}

	// A problem id with no matching row violates the submissions table's
	// foreign key — this simulates the DB half of Save failing after the
	// bucket upload already succeeded.
	nonexistentProblemID := uuid.New()

	_, _, err := Save(ctx, pool, bucket, "user_123", nonexistentProblemID, submitted, result)
	if err == nil {
		t.Fatal("expected an error from a foreign-key violation, got nil")
	}

	if len(objects) != 0 {
		t.Fatalf("expected the uploaded object to be rolled back, but %d object(s) remain: %v", len(objects), objects)
	}
}

func TestSubmit_ReturnsErrNotFoundForMissingProblem(t *testing.T) {
	pool, ctx := newTestPool(t)

	_, err := Submit(ctx, pool, nil, nil, "user_123", uuid.New(), nil)
	if !errors.Is(err, problems.ErrNotFound) {
		t.Fatalf("expected problems.ErrNotFound, got %v", err)
	}
}

func TestSubmit_FullHappyPath(t *testing.T) {
	manifest := []problems.ManifestEntry{
		{Path: "main.py", Role: problems.RoleStarter, ObjectKey: "starter/main.py"},
		{Path: "test_main.py", Role: problems.RoleTest, ObjectKey: "test/test_main.py"},
	}
	pool, ctx := newTestPool(t)
	problemID := insertTestProblemWithVariant(t, ctx, pool, manifest)

	bucket := newFakeBucket(t, map[string][]byte{
		"test/test_main.py": []byte("from main import add\n"),
	})
	judge0Client := newFakeJudge0(t, 3, "Accepted", "PASS test_main.py::test_add\n")

	sub, err := Submit(ctx, pool, bucket, judge0Client, "user_123", problemID, []CandidateFile{
		{Path: "main.py", Content: "def add(a, b):\n    return a + b\n"},
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if !sub.Result.Passed {
		t.Errorf("expected Passed=true, got %+v", sub.Result)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM submissions WHERE id = $1`, sub.ID) })
}
