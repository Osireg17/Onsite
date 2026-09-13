package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

// problemFetcher is the combined repository+storage call the get-problem
// handler depends on. The closure captures both the pool and storage client,
// keeping the handler testable without live infrastructure.
type problemFetcher func(ctx context.Context, id uuid.UUID, language string) (*GetProblemResponse, error)

type GetProblemResponse struct {
	ID         uuid.UUID              `json:"id"`
	Domain     string                 `json:"domain"`
	Difficulty string                 `json:"difficulty"`
	TaskTypes  string                 `json:"task_types"`
	Title      string                 `json:"title"`
	Language   string                 `json:"language"`
	Files      []problems.ProblemFile `json:"files"`
}

func GetProblemHandler(fetcher problemFetcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, "invalid problem id: must be a UUID", http.StatusBadRequest)
			return
		}

		lang := r.URL.Query().Get("language")
		if lang == "" {
			lang = "python"
		}

		resp, err := fetcher(r.Context(), id, lang)
		if err != nil {
			if errors.Is(err, problems.ErrNotFound) {
				http.Error(w, "problem not found", http.StatusNotFound)
				return
			}
			zap.L().Error("get problem failed", zap.Error(err))
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			zap.L().Error("encoding get problem response", zap.Error(err))
		}
	}
}
