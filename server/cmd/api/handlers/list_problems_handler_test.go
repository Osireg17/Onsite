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
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

func stubLister(probs []problems.Problem, total int, err error) problemLister {
	return func(_ context.Context, _ problems.ListParams) ([]problems.Problem, int, error) {
		return probs, total, err
	}
}

func capturingLister(got *problems.ListParams) problemLister {
	return func(_ context.Context, params problems.ListParams) ([]problems.Problem, int, error) {
		*got = params
		return []problems.Problem{}, 0, nil
	}
}

func TestListProblemsHandler_Defaults(t *testing.T) {
	var got problems.ListParams
	api := newTestAPI(t, Deps{ListProblems: capturingLister(&got)})

	w := api.Get("/problems")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got.Limit != 20 {
		t.Errorf("expected limit=20, got %d", got.Limit)
	}
	if got.Offset != 0 {
		t.Errorf("expected offset=0, got %d", got.Offset)
	}
	if got.Difficulty != nil {
		t.Errorf("expected nil difficulty, got %q", *got.Difficulty)
	}
	if got.Domain != nil {
		t.Errorf("expected nil domain, got %q", *got.Domain)
	}
}

func TestListProblemsHandler_PassesRequestingUserID(t *testing.T) {
	var got problems.ListParams
	api := newTestAPI(t, Deps{ListProblems: capturingLister(&got)})

	if w := api.Get("/problems"); w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	// The requesting user drives the derived per-problem solved flag, so it
	// must reach the repository.
	if got.UserID != "user_123" {
		t.Errorf("expected UserID=user_123, got %q", got.UserID)
	}
}

func TestListProblemsHandler_401WithoutAuthContext(t *testing.T) {
	api := newTestAPIWithAuth(t, Deps{ListProblems: stubLister(nil, 0, nil)}, noClaimsAuth)

	if w := api.Get("/problems"); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestListProblemsHandler_ValidFilters(t *testing.T) {
	var got problems.ListParams
	api := newTestAPI(t, Deps{ListProblems: capturingLister(&got)})

	w := api.Get("/problems?difficulty=easy&domain=fintech")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got.Difficulty == nil || *got.Difficulty != "easy" {
		t.Errorf("expected difficulty=easy, got %v", got.Difficulty)
	}
	if got.Domain == nil || *got.Domain != "fintech" {
		t.Errorf("expected domain=fintech, got %v", got.Domain)
	}
}

func TestListProblemsHandler_AcceptsEveryGeneratedEnumValue(t *testing.T) {
	api := newTestAPI(t, Deps{ListProblems: stubLister(nil, 0, nil)})

	for _, d := range generation.Difficulties() {
		if w := api.Get("/problems?difficulty=" + string(d)); w.Code != http.StatusOK {
			t.Errorf("difficulty=%s: expected 200, got %d", d, w.Code)
		}
	}
	for _, d := range generation.Domains() {
		if w := api.Get("/problems?domain=" + string(d)); w.Code != http.StatusOK {
			t.Errorf("domain=%s: expected 200, got %d", d, w.Code)
		}
	}
}

func TestListProblemsHandler_ValidPagination(t *testing.T) {
	var got problems.ListParams
	api := newTestAPI(t, Deps{ListProblems: capturingLister(&got)})

	w := api.Get("/problems?limit=50&offset=100")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if got.Limit != 50 {
		t.Errorf("expected limit=50, got %d", got.Limit)
	}
	if got.Offset != 100 {
		t.Errorf("expected offset=100, got %d", got.Offset)
	}
}

func TestListProblemsHandler_422OnInvalidParams(t *testing.T) {
	for _, query := range []string{
		"?difficulty=extreme",
		"?domain=neverland",
		"?limit=0",
		"?limit=101",
		"?limit=-1",
		"?limit=abc",
		"?offset=-1",
		"?offset=abc",
	} {
		t.Run(query, func(t *testing.T) {
			api := newTestAPI(t, Deps{ListProblems: stubLister(nil, 0, nil)})

			w := api.Get("/problems" + query)

			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestListProblemsHandler_LimitBoundaryValid(t *testing.T) {
	for _, l := range []string{"1", "100"} {
		api := newTestAPI(t, Deps{ListProblems: stubLister(nil, 0, nil)})

		if w := api.Get("/problems?limit=" + l); w.Code != http.StatusOK {
			t.Errorf("limit=%s: expected 200, got %d", l, w.Code)
		}
	}
}

func TestListProblemsHandler_200WithData(t *testing.T) {
	stub := []problems.Problem{
		{ID: uuid.New(), Domain: "fintech", TaskTypes: "bug-fix", Difficulty: "easy", CreatedAt: time.Now()},
	}
	api := newTestAPI(t, Deps{ListProblems: stubLister(stub, 1, nil)})

	w := api.Get("/problems")

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	var resp ListProblemsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Total != 1 {
		t.Errorf("expected total=1, got %d", resp.Total)
	}
	if resp.Limit != 20 {
		t.Errorf("expected limit=20 (default), got %d", resp.Limit)
	}
	if resp.Offset != 0 {
		t.Errorf("expected offset=0, got %d", resp.Offset)
	}
	if len(resp.Data) != 1 {
		t.Errorf("expected 1 problem in data, got %d", len(resp.Data))
	}
}

func TestListProblemsHandler_200EmptyDataIsArrayNotNull(t *testing.T) {
	for name, lister := range map[string]problemLister{
		"empty slice": stubLister([]problems.Problem{}, 0, nil),
		"nil slice":   stubLister(nil, 0, nil),
	} {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t, Deps{ListProblems: lister})

			w := api.Get("/problems")

			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
				t.Fatalf("decoding response: %v", err)
			}
			if string(raw["data"]) != "[]" {
				t.Errorf("expected data=[], got %s", raw["data"])
			}
		})
	}
}

func TestListProblemsHandler_500OnRepositoryError(t *testing.T) {
	api := newTestAPI(t, Deps{ListProblems: stubLister(nil, 0, errors.New("db down"))})

	w := api.Get("/problems")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "db down") {
		t.Error("internal error details must not leak to the client")
	}
}
