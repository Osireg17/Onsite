package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

func capturingProblemLister(got *problems.ListParams) problemLister {
	return func(_ context.Context, params problems.ListParams) ([]problems.Problem, int, error) {
		*got = params
		return []problems.Problem{}, 0, nil
	}
}

func TestListProblemsHandler_Defaults(t *testing.T) {
	var got problems.ListParams
	api := newTestAPI(t, Deps{ListProblems: capturingProblemLister(&got)})

	w := api.Get("/problems")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got.Limit != 20 || got.Offset != 0 {
		t.Errorf("expected limit=20 offset=0, got limit=%d offset=%d", got.Limit, got.Offset)
	}
	if got.UserID != "" {
		t.Errorf("expected empty UserID (no solved flag for admin), got %q", got.UserID)
	}
	if got.Difficulty != nil || got.Domain != nil {
		t.Errorf("expected no filters, got difficulty=%v domain=%v", got.Difficulty, got.Domain)
	}
}

func TestListProblemsHandler_PassesPagination(t *testing.T) {
	var got problems.ListParams
	api := newTestAPI(t, Deps{ListProblems: capturingProblemLister(&got)})

	if w := api.Get("/problems?limit=50&offset=100"); w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got.Limit != 50 || got.Offset != 100 {
		t.Errorf("expected limit=50 offset=100, got limit=%d offset=%d", got.Limit, got.Offset)
	}
}

func TestListProblemsHandler_RejectsOutOfRangePagination(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=101", "limit=-1", "offset=-1", "limit=abc"} {
		t.Run(query, func(t *testing.T) {
			var got problems.ListParams
			api := newTestAPI(t, Deps{ListProblems: capturingProblemLister(&got)})

			if w := api.Get("/problems?" + query); w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d", w.Code)
			}
			if got.Limit != 0 {
				t.Error("lister must not run for invalid input")
			}
		})
	}
}

func TestListProblemsHandler_MapsRowsWithoutSolved(t *testing.T) {
	id := uuid.New()
	created := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	api := newTestAPI(t, Deps{ListProblems: func(context.Context, problems.ListParams) ([]problems.Problem, int, error) {
		return []problems.Problem{{
			ID: id, Domain: "fintech", TaskTypes: "bug_fix", Difficulty: "easy",
			Title: "Ledger rounding", CreatedAt: created, Solved: true,
		}}, 41, nil
	}})

	w := api.Get("/problems?limit=1&offset=40")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Data   []map[string]any `json:"data"`
		Total  int              `json:"total"`
		Limit  int              `json:"limit"`
		Offset int              `json:"offset"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if body.Total != 41 || body.Limit != 1 || body.Offset != 40 || len(body.Data) != 1 {
		t.Fatalf("unexpected envelope: %+v", body)
	}
	row := body.Data[0]
	if row["id"] != id.String() || row["title"] != "Ledger rounding" || row["domain"] != "fintech" ||
		row["task_types"] != "bug_fix" || row["difficulty"] != "easy" {
		t.Errorf("unexpected row: %v", row)
	}
	if _, has := row["solved"]; has {
		t.Error("admin view must not expose the per-user solved flag")
	}
}

func TestListProblemsHandler_EmptyCorpusReturnsEmptyArray(t *testing.T) {
	api := newTestAPI(t, Deps{ListProblems: func(context.Context, problems.ListParams) ([]problems.Problem, int, error) {
		return nil, 0, nil
	}})

	w := api.Get("/problems")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"data":[]`) {
		t.Errorf("expected data to be [], got %s", w.Body.String())
	}
}

func TestListProblemsHandler_500OnRepositoryError(t *testing.T) {
	api := newTestAPI(t, Deps{ListProblems: func(context.Context, problems.ListParams) ([]problems.Problem, int, error) {
		return nil, 0, errors.New("connection refused: db.internal:5432")
	}})

	w := api.Get("/problems")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Server Error") {
		t.Errorf("expected generic Server Error message, got %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "db.internal") {
		t.Error("internal error details must not leak to the caller")
	}
}
