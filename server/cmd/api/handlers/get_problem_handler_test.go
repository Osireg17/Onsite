package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

// --- getProblemHandler helpers ---

func stubFetcher(resp *GetProblemResponse, err error) problemFetcher {
	return func(_ context.Context, _ uuid.UUID, _ string) (*GetProblemResponse, error) {
		return resp, err
	}
}

// withChiID attaches chi route context so chi.URLParam(r, "id") works in unit tests.
func withChiID(r *http.Request, idStr string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", idStr)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// --- GetProblemHandler HTTP contract tests ---

func TestGetProblemHandler_200(t *testing.T) {
	id := uuid.New()
	resp := &GetProblemResponse{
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
	handler := GetProblemHandler(stubFetcher(resp, nil))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/"+id.String(), nil), id.String())
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	var got GetProblemResponse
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
	handler := GetProblemHandler(stubFetcher(nil, nil))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/not-a-uuid", nil), "not-a-uuid")
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestGetProblemHandler_404OnNotFound(t *testing.T) {
	id := uuid.New()
	handler := GetProblemHandler(stubFetcher(nil, problems.ErrNotFound))

	w := httptest.NewRecorder()
	r := withChiID(httptest.NewRequest("GET", "/problems/"+id.String(), nil), id.String())
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetProblemHandler_500OnError(t *testing.T) {
	id := uuid.New()
	handler := GetProblemHandler(stubFetcher(nil, errors.New("storage down")))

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
	fetcher := func(_ context.Context, _ uuid.UUID, language string) (*GetProblemResponse, error) {
		capturedLang = language
		return &GetProblemResponse{ID: id, Language: language, Files: []problems.ProblemFile{}}, nil
	}
	handler := GetProblemHandler(fetcher)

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
