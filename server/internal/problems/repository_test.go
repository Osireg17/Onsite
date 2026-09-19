//go:build integration

// Integration tests for ListProblems — require a real Postgres database.
//
// Run with:
//
//	DATABASE_URL=... go test -tags=integration ./internal/problems/... -run TestListProblems -v
package problems

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/postgres"
)

func newTestPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping ListProblems integration tests")
	}
	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connecting to test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

// insertTestProblem seeds one problems row and registers its DELETE as a
// t.Cleanup. Cleanup functions run in LIFO order, so row deletes fire before
// pool.Close — registered in newTestPool first.
func insertTestProblem(t *testing.T, ctx context.Context, pool *pgxpool.Pool, domain, difficulty string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO problems (id, domain, task_types, difficulty) VALUES ($1, $2, $3, $4)`,
		id, domain, "bug-fix", difficulty,
	)
	if err != nil {
		t.Fatalf("inserting test problem: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM problems WHERE id = $1`, id)
	})
	return id
}

func ptr(s string) *string { return &s }

// insertTestProblemWithTitle seeds a problems row with the given title
// (nil for a NULL title, as a pre-000005 row would have) and registers its
// DELETE as a t.Cleanup.
func insertTestProblemWithTitle(t *testing.T, ctx context.Context, pool *pgxpool.Pool, title *string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO problems (id, domain, task_types, difficulty, title) VALUES ($1, $2, $3, $4, $5)`,
		id, "fintech", "bug-fix", "easy", title,
	)
	if err != nil {
		t.Fatalf("inserting test problem: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM problems WHERE id = $1`, id)
	})
	return id
}

func TestListProblems_NoFilter(t *testing.T) {
	pool, ctx := newTestPool(t)
	insertTestProblem(t, ctx, pool, "fintech", "easy")
	insertTestProblem(t, ctx, pool, "healthcare", "medium")
	insertTestProblem(t, ctx, pool, "ecommerce", "hard")

	probs, total, err := ListProblems(ctx, pool, ListParams{Limit: 100, Offset: 0})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}
	if total < 3 {
		t.Errorf("expected total >= 3, got %d", total)
	}
	if len(probs) < 3 {
		t.Errorf("expected at least 3 results, got %d", len(probs))
	}
	for i := 1; i < len(probs); i++ {
		if probs[i-1].CreatedAt.Before(probs[i].CreatedAt) {
			t.Errorf("result not in descending created_at order at index %d", i)
		}
	}
}

func TestListProblems_FilterDifficulty(t *testing.T) {
	pool, ctx := newTestPool(t)
	easyID := insertTestProblem(t, ctx, pool, "fintech", "easy")
	insertTestProblem(t, ctx, pool, "fintech", "hard")

	probs, total, err := ListProblems(ctx, pool, ListParams{Difficulty: ptr("easy"), Limit: 100, Offset: 0})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}

	found := false
	for _, p := range probs {
		if p.Difficulty != "easy" {
			t.Errorf("got non-easy problem %s in easy-filtered result", p.ID)
		}
		if p.ID == easyID {
			found = true
		}
	}
	if !found {
		t.Errorf("seeded easy problem %s not found in results", easyID)
	}
	if total != len(probs) {
		t.Errorf("total=%d does not match result count=%d", total, len(probs))
	}
}

func TestListProblems_FilterDomain(t *testing.T) {
	pool, ctx := newTestPool(t)
	fintechID := insertTestProblem(t, ctx, pool, "fintech", "easy")
	insertTestProblem(t, ctx, pool, "healthcare", "easy")

	probs, total, err := ListProblems(ctx, pool, ListParams{Domain: ptr("fintech"), Limit: 100, Offset: 0})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}

	found := false
	for _, p := range probs {
		if p.Domain != "fintech" {
			t.Errorf("got non-fintech problem %s in fintech-filtered result", p.ID)
		}
		if p.ID == fintechID {
			found = true
		}
	}
	if !found {
		t.Errorf("seeded fintech problem %s not found in results", fintechID)
	}
	if total != len(probs) {
		t.Errorf("total=%d does not match result count=%d", total, len(probs))
	}
}

func TestListProblems_FilterBoth(t *testing.T) {
	pool, ctx := newTestPool(t)
	targetID := insertTestProblem(t, ctx, pool, "fintech", "hard")
	insertTestProblem(t, ctx, pool, "fintech", "easy")
	insertTestProblem(t, ctx, pool, "healthcare", "hard")
	insertTestProblem(t, ctx, pool, "healthcare", "easy")

	probs, total, err := ListProblems(ctx, pool, ListParams{
		Difficulty: ptr("hard"),
		Domain:     ptr("fintech"),
		Limit:      100,
		Offset:     0,
	})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}

	found := false
	for _, p := range probs {
		if p.Difficulty != "hard" || p.Domain != "fintech" {
			t.Errorf("result %s does not match difficulty=hard domain=fintech", p.ID)
		}
		if p.ID == targetID {
			found = true
		}
	}
	if !found {
		t.Errorf("target problem %s not found in results", targetID)
	}
	if total != len(probs) {
		t.Errorf("total=%d does not match result count=%d", total, len(probs))
	}
}

func TestListProblems_Pagination(t *testing.T) {
	pool, ctx := newTestPool(t)
	// Seed 5 problems with the same domain/difficulty so we can filter to an
	// isolated set and get predictable counts.
	for i := 0; i < 5; i++ {
		insertTestProblem(t, ctx, pool, "logistics", "medium")
	}

	params := ListParams{Domain: ptr("logistics"), Difficulty: ptr("medium"), Limit: 2, Offset: 0}

	page1, total, err := ListProblems(ctx, pool, params)
	if err != nil {
		t.Fatalf("ListProblems page1 failed: %v", err)
	}
	if total < 5 {
		t.Errorf("expected total >= 5, got %d", total)
	}
	if len(page1) != 2 {
		t.Errorf("expected 2 results on page1, got %d", len(page1))
	}

	params.Offset = 4
	page3, total2, err := ListProblems(ctx, pool, params)
	if err != nil {
		t.Fatalf("ListProblems page3 failed: %v", err)
	}
	if total2 != total {
		t.Errorf("total changed between pages: %d vs %d", total, total2)
	}
	if len(page3) < 1 {
		t.Errorf("expected at least 1 result at offset=4, got %d", len(page3))
	}

	// Pages must not overlap.
	page1IDs := make(map[uuid.UUID]bool, len(page1))
	for _, p := range page1 {
		page1IDs[p.ID] = true
	}
	for _, p := range page3 {
		if page1IDs[p.ID] {
			t.Errorf("problem %s appeared on both page1 and page3", p.ID)
		}
	}
}

func TestListProblems_EmptyResult(t *testing.T) {
	pool, ctx := newTestPool(t)

	// The domain column has no CHECK constraint, so we can pass an arbitrary
	// value that no generated problem can ever carry. A fresh UUID guarantees
	// zero matches even if the shared corpus grows.
	nonce := uuid.New().String()

	probs, total, err := ListProblems(ctx, pool, ListParams{
		Domain: &nonce,
		Limit:  20,
		Offset: 0,
	})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}
	if total != 0 {
		t.Errorf("expected total=0, got %d", total)
	}
	if probs == nil {
		t.Error("expected non-nil empty slice, got nil")
	}
	if len(probs) != 0 {
		t.Errorf("expected 0 results, got %d", len(probs))
	}
}

func TestListProblems_CoalescesNullTitleToEmptyString(t *testing.T) {
	pool, ctx := newTestPool(t)
	id := insertTestProblemWithTitle(t, ctx, pool, nil)

	probs, _, err := ListProblems(ctx, pool, ListParams{Limit: 100})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}

	found := false
	for _, p := range probs {
		if p.ID != id {
			continue
		}
		found = true
		if p.Title != "" {
			t.Errorf("expected a NULL title to COALESCE to \"\", got %q", p.Title)
		}
	}
	if !found {
		t.Errorf("seeded problem %s not found in results", id)
	}
}

func TestListProblems_ReturnsNonEmptyTitle(t *testing.T) {
	pool, ctx := newTestPool(t)
	id := insertTestProblemWithTitle(t, ctx, pool, ptr("Rate Limiter Token Bucket"))

	probs, _, err := ListProblems(ctx, pool, ListParams{Limit: 100})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}

	found := false
	for _, p := range probs {
		if p.ID != id {
			continue
		}
		found = true
		if p.Title != "Rate Limiter Token Bucket" {
			t.Errorf("expected the seeded title, got %q", p.Title)
		}
	}
	if !found {
		t.Errorf("seeded problem %s not found in results", id)
	}
}

func TestListIDsMissingTitle_OnlyReturnsNullTitleRows(t *testing.T) {
	pool, ctx := newTestPool(t)
	titledID := insertTestProblemWithTitle(t, ctx, pool, ptr("Already Titled"))
	untitledID := insertTestProblemWithTitle(t, ctx, pool, nil)

	ids, err := ListIDsMissingTitle(ctx, pool)
	if err != nil {
		t.Fatalf("ListIDsMissingTitle failed: %v", err)
	}

	var foundUntitled, foundTitled bool
	for _, id := range ids {
		if id == untitledID {
			foundUntitled = true
		}
		if id == titledID {
			foundTitled = true
		}
	}
	if !foundUntitled {
		t.Errorf("expected untitled problem %s to be in the missing-title list", untitledID)
	}
	if foundTitled {
		t.Errorf("expected already-titled problem %s to not be in the missing-title list", titledID)
	}
}

func TestUpdateTitle_SetsTitleAndRemovesFromMissingList(t *testing.T) {
	pool, ctx := newTestPool(t)
	id := insertTestProblemWithTitle(t, ctx, pool, nil)

	if err := UpdateTitle(ctx, pool, id, "LRU Cache with TTL Eviction"); err != nil {
		t.Fatalf("UpdateTitle failed: %v", err)
	}

	probs, _, err := ListProblems(ctx, pool, ListParams{Limit: 100})
	if err != nil {
		t.Fatalf("ListProblems failed: %v", err)
	}
	found := false
	for _, p := range probs {
		if p.ID != id {
			continue
		}
		found = true
		if p.Title != "LRU Cache with TTL Eviction" {
			t.Errorf("expected the updated title, got %q", p.Title)
		}
	}
	if !found {
		t.Errorf("updated problem %s not found in results", id)
	}

	ids, err := ListIDsMissingTitle(ctx, pool)
	if err != nil {
		t.Fatalf("ListIDsMissingTitle failed: %v", err)
	}
	for _, missingID := range ids {
		if missingID == id {
			t.Errorf("expected now-titled problem %s to no longer appear in the missing-title list", id)
		}
	}
}

// insertTestSubmission seeds one submissions row for a user/problem and
// registers its DELETE as a t.Cleanup (the problem's cascade would also remove
// it, but an explicit delete keeps the row from outliving a test that reuses
// the problem).
func insertTestSubmission(t *testing.T, ctx context.Context, pool *pgxpool.Pool, problemID uuid.UUID, userID string, passed bool) {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO submissions (id, user_id, problem_id, language, file_manifest, test_results, passed)
		 VALUES ($1, $2, $3, 'python', '[]'::jsonb, '{}'::jsonb, $4)`,
		id, userID, problemID, passed,
	)
	if err != nil {
		t.Fatalf("inserting test submission: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM submissions WHERE id = $1`, id)
	})
}

func solvedForProblem(t *testing.T, probs []Problem, id uuid.UUID) bool {
	t.Helper()
	for _, p := range probs {
		if p.ID == id {
			return p.Solved
		}
	}
	t.Fatalf("problem %s not found in results", id)
	return false
}

func TestListProblems_SolvedReflectsUsersPassingSubmission(t *testing.T) {
	pool, ctx := newTestPool(t)
	problemID := insertTestProblem(t, ctx, pool, "fintech", "easy")

	// solver passed it; struggler only ever failed; onlooker never attempted it.
	insertTestSubmission(t, ctx, pool, problemID, "user_solver", true)
	insertTestSubmission(t, ctx, pool, problemID, "user_struggler", false)

	cases := map[string]struct {
		userID string
		want   bool
	}{
		"passing submission marks solved":      {"user_solver", true},
		"only-failing submissions is unsolved": {"user_struggler", false},
		"no submissions is unsolved":           {"user_onlooker", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			probs, _, err := ListProblems(ctx, pool, ListParams{Limit: 100, UserID: tc.userID})
			if err != nil {
				t.Fatalf("ListProblems failed: %v", err)
			}
			if got := solvedForProblem(t, probs, problemID); got != tc.want {
				t.Errorf("solved = %v, want %v", got, tc.want)
			}
		})
	}
}
