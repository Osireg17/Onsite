package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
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

// --- listProblemsHandler HTTP contract tests ---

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
	handler := listProblemsHandler(stubLister(stub, 1, nil))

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
	handler := listProblemsHandler(stubLister([]problems.Problem{}, 0, nil))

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
	handler := listProblemsHandler(stubLister(nil, 0, nil))

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/problems?difficulty=extreme", nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestListProblemsHandler_500OnRepositoryError(t *testing.T) {
	handler := listProblemsHandler(stubLister(nil, 0, errors.New("db down")))

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/problems", nil)
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

// --- getProblemHandler helpers ---

func stubFetcher(resp *getProblemResponse, err error) problemFetcher {
	return func(_ context.Context, _ uuid.UUID, _ string) (*getProblemResponse, error) {
		return resp, err
	}
}

// withChiID attaches chi route context so chi.URLParam(r, "id") works in unit tests.
func withChiID(r *http.Request, idStr string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", idStr)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// --- getProblemHandler HTTP contract tests ---

func TestGetProblemHandler_200(t *testing.T) {
	id := uuid.New()
	resp := &getProblemResponse{
		ID:         id,
		Domain:     "fintech",
		Difficulty: "easy",
		TaskTypes:  "bug-fix",
		Language:   "python",
		Files: []problems.ProblemFile{
			{Path: "main.py", Content: "# code", Role: problems.RoleSource},
			{Path: "README.md", Content: "# spec", Role: problems.RoleSpec},
			{Path: "test_main.py", Content: "# test", Role: problems.RoleTest},
		},
	}
	handler := getProblemHandler(stubFetcher(resp, nil))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/"+id.String(), nil), id.String())
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	var got getProblemResponse
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.ID != id {
		t.Errorf("expected id=%s, got %s", id, got.ID)
	}
	if got.Language != "python" {
		t.Errorf("expected language=python, got %q", got.Language)
	}
	if len(got.Files) != 3 {
		t.Errorf("expected 3 files, got %d", len(got.Files))
	}
	if got.Files[0].Role != problems.RoleSource {
		t.Errorf("expected first file role=%q, got %q", problems.RoleSource, got.Files[0].Role)
	}
}

func TestGetProblemHandler_400OnBadUUID(t *testing.T) {
	handler := getProblemHandler(stubFetcher(nil, nil))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/not-a-uuid", nil), "not-a-uuid")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetProblemHandler_404OnNotFound(t *testing.T) {
	id := uuid.New()
	handler := getProblemHandler(stubFetcher(nil, problems.ErrNotFound))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/"+id.String(), nil), id.String())
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetProblemHandler_500OnError(t *testing.T) {
	id := uuid.New()
	handler := getProblemHandler(stubFetcher(nil, errors.New("storage down")))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/"+id.String(), nil), id.String())
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
}

func TestGetProblemHandler_DefaultsToLanguagePython(t *testing.T) {
	id := uuid.New()
	var capturedLang string
	fetcher := func(_ context.Context, _ uuid.UUID, language string) (*getProblemResponse, error) {
		capturedLang = language
		return &getProblemResponse{ID: id, Language: language, Files: []problems.ProblemFile{}}, nil
	}
	handler := getProblemHandler(fetcher)

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/"+id.String(), nil), id.String())
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if capturedLang != "python" {
		t.Errorf("expected default language=python, got %q", capturedLang)
	}
}
