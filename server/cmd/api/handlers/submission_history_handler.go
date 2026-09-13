// Package handlers contains HTTP handlers shared by the API entrypoint.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/middleware"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

type submissionHistoryParams struct {
	Limit  int
	Offset int
}

func parseSubmissionHistoryParams(r *http.Request) (submissionHistoryParams, error) {
	params := submissionHistoryParams{Limit: 20, Offset: 0}

	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit <= 0 || limit > 100 {
			return params, fmt.Errorf("invalid limit %q: must be an integer between 1 and 100", rawLimit)
		}
		params.Limit = limit
	}

	if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {
		offset, err := strconv.Atoi(rawOffset)
		if err != nil || offset < 0 {
			return params, fmt.Errorf("invalid offset %q: must be a non-negative integer", rawOffset)
		}
		params.Offset = offset
	}

	return params, nil
}

type submissionHistoryLister func(ctx context.Context, userID string, problemID uuid.UUID, limit, offset int) ([]submissions.HistoryItem, int, error)

type listSubmissionHistoryResponse struct {
	Data   []submissions.HistoryItem `json:"data"`
	Total  int                       `json:"total"`
	Limit  int                       `json:"limit"`
	Offset int                       `json:"offset"`
}

// ListSubmissionHistoryHandler returns the current user's attempts for one
// problem without loading submitted files or detailed grading results.
func ListSubmissionHistoryHandler(lister submissionHistoryLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.UserIDFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		problemID, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, "invalid problem id: must be a UUID", http.StatusBadRequest)
			return
		}

		params, err := parseSubmissionHistoryParams(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		items, total, err := lister(r.Context(), userID, problemID, params.Limit, params.Offset)
		if err != nil {
			if errors.Is(err, problems.ErrNotFound) {
				http.Error(w, "problem not found", http.StatusNotFound)
				return
			}
			zap.L().Error("list submission history failed", zap.Error(err))
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		if items == nil {
			items = []submissions.HistoryItem{}
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(listSubmissionHistoryResponse{
			Data:   items,
			Total:  total,
			Limit:  params.Limit,
			Offset: params.Offset,
		}); err != nil {
			zap.L().Error("encoding submission history response", zap.Error(err))
		}
	}
}
