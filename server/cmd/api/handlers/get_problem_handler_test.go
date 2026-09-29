package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

func stubFetcher(resp *GetProblemResponse, err error) problemFetcher {
	return func(_ context.Context, _ uuid.UUID, _ string) (*GetProblemResponse, error) {
		return resp, err
	}
}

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
	api := newTestAPI(t, Deps{GetProblem: stubFetcher(resp, nil)})

	w := api.Get("/problems/" + id.String())

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}

	var got GetProblemResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.ID != id {
		t.Errorf("expected id=%s, got %s", id, got.ID)
	}
	if got.Language != "python" {
		t.Errorf("expected language=python, got %q", got.Language)
	}
	if len(got.Files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(got.Files))
	}
	if got.Files[0].Role != problems.RoleSource {
		t.Errorf("expected first file role=%q, got %q", problems.RoleSource, got.Files[0].Role)
	}
}

func TestGetProblemHandler_422OnBadUUID(t *testing.T) {
	api := newTestAPI(t, Deps{GetProblem: stubFetcher(nil, nil)})

	w := api.Get("/problems/not-a-uuid")

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
}

func TestGetProblemHandler_404OnNotFound(t *testing.T) {
	api := newTestAPI(t, Deps{GetProblem: stubFetcher(nil, problems.ErrNotFound)})

	w := api.Get("/problems/" + uuid.NewString())

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}

func TestGetProblemHandler_409OnUnavailableProblem(t *testing.T) {
	api := newTestAPI(t, Deps{GetProblem: stubFetcher(nil, problems.ErrUnavailable)})

	w := api.Get("/problems/" + uuid.NewString())

	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "problem unavailable") {
		t.Fatalf("expected actionable error, got %s", w.Body.String())
	}
}

func TestGetProblemHandler_500OnError(t *testing.T) {
	api := newTestAPI(t, Deps{GetProblem: stubFetcher(nil, errors.New("storage down"))})

	w := api.Get("/problems/" + uuid.NewString())

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "storage down") {
		t.Error("internal error details must not leak to the client")
	}
}

func TestGetProblemHandler_DefaultsToLanguagePython(t *testing.T) {
	for name, query := range map[string]string{
		"absent": "",
		"empty":  "?language=",
	} {
		t.Run(name, func(t *testing.T) {
			id := uuid.New()
			var capturedLang string
			fetcher := func(_ context.Context, _ uuid.UUID, language string) (*GetProblemResponse, error) {
				capturedLang = language
				return &GetProblemResponse{ID: id, Language: language, Files: []problems.ProblemFile{}}, nil
			}
			api := newTestAPI(t, Deps{GetProblem: fetcher})

			w := api.Get("/problems/" + id.String() + query)

			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
			}
			if capturedLang != "python" {
				t.Errorf("expected default language=python, got %q", capturedLang)
			}
		})
	}
}
