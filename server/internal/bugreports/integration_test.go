//go:build integration

// Run with:
//
//	DATABASE_URL=... go test -tags=integration ./internal/bugreports/... -v
package bugreports

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/postgres"
	"github.com/osiobomighie/onsite/server/internal/storage/storagetest"
)

func newTestPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping bugreports integration tests")
	}
	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connecting to test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func cleanupReport(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM bug_reports WHERE id = $1`, id) })
}

func TestCreate_WithImageStoresKeyAndObject(t *testing.T) {
	pool, ctx := newTestPool(t)
	objects := map[string][]byte{}
	bucket := storagetest.NewFakeBucket(t, objects)

	id, err := Create(ctx, pool, bucket, "user_1", Input{Title: " Crash ", Message: "it broke", Image: pngBytes})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	cleanupReport(t, ctx, pool, id)

	var title string
	var key *string
	if err := pool.QueryRow(ctx, `SELECT title, image_key FROM bug_reports WHERE id = $1`, id).Scan(&title, &key); err != nil {
		t.Fatalf("reading row: %v", err)
	}
	if title != "Crash" {
		t.Fatalf("title = %q, want trimmed %q", title, "Crash")
	}
	if key == nil || !strings.HasPrefix(*key, "bug-reports/") || !strings.HasSuffix(*key, ".png") {
		t.Fatalf("image_key = %v, want bug-reports/<id>.png", key)
	}
	if _, ok := objects[*key]; !ok {
		t.Fatalf("object %q missing from bucket", *key)
	}
}

func TestCreate_WithoutImageLeavesKeyNullAndSkipsBucket(t *testing.T) {
	pool, ctx := newTestPool(t)
	objects := map[string][]byte{}
	bucket := storagetest.NewFakeBucket(t, objects)

	id, err := Create(ctx, pool, bucket, "user_1", Input{Title: "t", Message: "m"})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	cleanupReport(t, ctx, pool, id)

	var key *string
	if err := pool.QueryRow(ctx, `SELECT image_key FROM bug_reports WHERE id = $1`, id).Scan(&key); err != nil {
		t.Fatalf("reading row: %v", err)
	}
	if key != nil || len(objects) != 0 {
		t.Fatalf("image_key = %v, objects = %d; want NULL and none", key, len(objects))
	}
}

func TestCreate_InvalidInputUploadsNothing(t *testing.T) {
	pool, ctx := newTestPool(t)
	objects := map[string][]byte{}
	bucket := storagetest.NewFakeBucket(t, objects)

	_, err := Create(ctx, pool, bucket, "user_1", Input{Title: "t", Message: "m", Image: []byte("not an image")})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
	if len(objects) != 0 {
		t.Fatalf("bucket has %d objects, want 0", len(objects))
	}
}

func TestCreate_InsertFailureRollsBackUpload(t *testing.T) {
	pool, ctx := newTestPool(t)
	objects := map[string][]byte{}
	bucket := storagetest.NewFakeBucket(t, objects)

	pool.Close() // the insert now fails after the upload has succeeded
	if _, err := Create(ctx, pool, bucket, "user_1", Input{Title: "t", Message: "m", Image: pngBytes}); err == nil {
		t.Fatal("expected an error from the closed pool")
	}
	if len(objects) != 0 {
		t.Fatalf("bucket has %d objects after rollback, want 0", len(objects))
	}
}
