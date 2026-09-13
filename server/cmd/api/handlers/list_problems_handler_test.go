package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

// --- parseListParams unit tests ---

func TestParseListParams_Defaults(t *testing.T) {
	r := httptest.NewRequest("GET", "/problems", nil)
	params, err := parseListParams(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != 20 {
		t.Errorf("expected limit=20, got %d", params.Limit)
	}
	if params.Offset != 0 {
		t.Errorf("expected offset=0, got %d", params.Offset)
	}
	if params.Difficulty != nil {
		t.Errorf("expected nil difficulty, got %q", *params.Difficulty)
	}
	if params.Domain != nil {
		t.Errorf("expected nil domain, got %q", *params.Domain)
	}
}

func TestParseListParams_ValidFilters(t *testing.T) {
	r := httptest.NewRequest("GET", "/problems?difficulty=easy&domain=fintech", nil)
	params, err := parseListParams(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Difficulty == nil || *params.Difficulty != "easy" {
		t.Errorf("expected difficulty=easy, got %v", params.Difficulty)
	}
	if params.Domain == nil || *params.Domain != "fintech" {
		t.Errorf("expected domain=fintech, got %v", params.Domain)
	}
}

func TestParseListParams_ValidPagination(t *testing.T) {
	r := httptest.NewRequest("GET", "/problems?limit=50&offset=100", nil)
	params, err := parseListParams(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != 50 {
		t.Errorf("expected limit=50, got %d", params.Limit)
	}
	if params.Offset != 100 {
		t.Errorf("expected offset=100, got %d", params.Offset)
	}
}

func TestParseListParams_InvalidDifficulty(t *testing.T) {
	r := httptest.NewRequest("GET", "/problems?difficulty=extreme", nil)
	_, err := parseListParams(r)
	if err == nil {
		t.Fatal("expected an error for invalid difficulty, got nil")
	}
}

func TestParseListParams_InvalidDomain(t *testing.T) {
	r := httptest.NewRequest("GET", "/problems?domain=neverland", nil)
	_, err := parseListParams(r)
	if err == nil {
		t.Fatal("expected an error for invalid domain, got nil")
	}
}

func TestParseListParams_LimitOutOfRange(t *testing.T) {
	for _, l := range []string{"0", "101", "-1", "abc"} {
		r := httptest.NewRequest("GET", "/problems?limit="+l, nil)
		_, err := parseListParams(r)
		if err == nil {
			t.Errorf("expected an error for limit=%q, got nil", l)
		}
	}
}

func TestParseListParams_LimitBoundaryValid(t *testing.T) {
	for _, l := range []string{"1", "100"} {
		r := httptest.NewRequest("GET", "/problems?limit="+l, nil)
		_, err := parseListParams(r)
		if err != nil {
			t.Errorf("unexpected error for limit=%q: %v", l, err)
		}
	}
}

func TestParseListParams_NegativeOffset(t *testing.T) {
	r := httptest.NewRequest("GET", "/problems?offset=-1", nil)
	_, err := parseListParams(r)
	if err == nil {
		t.Fatal("expected an error for offset=-1, got nil")
	}
}

// --- ListProblemsHandler HTTP contract tests ---

func stubLister(probs []problems.Problem, total int, err error) problemLister {
	return func(_ context.Context, _ problems.ListParams) ([]problems.Problem, int, error) {
		return probs, total, err
	}
}

func TestListProblemsHandler_200WithData(t *testing.T) {
	now := time.Now()
	stub := []problems.Problem{
		{ID: uuid.New(), Domain: "fintech", TaskTypes: "bug-fix", Difficulty: "easy", CreatedAt: now},
	}
	handler := ListProblemsHandler(stubLister(stub, 1, nil))

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/problems", nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	var resp listProblemsResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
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

func TestListProblemsHandler_200EmptyData(t *testing.T) {
	handler := ListProblemsHandler(stubLister([]problems.Problem{}, 0, nil))

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/problems", nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}

	// data must be [] not null in JSON.
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(w.Body).Decode(&raw); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if string(raw["data"]) != "[]" {
		t.Errorf("expected data=[], got %s", raw["data"])
	}
}

func TestListProblemsHandler_400OnBadParam(t *testing.T) {
	handler := ListProblemsHandler(stubLister(nil, 0, nil))

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/problems?difficulty=extreme", nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListProblemsHandler_500OnRepositoryError(t *testing.T) {
	handler := ListProblemsHandler(stubLister(nil, 0, errors.New("db down")))

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/problems", nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}
