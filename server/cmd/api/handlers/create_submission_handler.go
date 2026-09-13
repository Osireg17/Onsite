package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	authMiddleware "github.com/osiobomighie/onsite/server/internal/middleware"

	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

type submissionFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type createSubmissionRequest struct {
	ProblemID uuid.UUID        `json:"problem_id"`
	Files     []submissionFile `json:"files"`
}

type createSubmissionResponse struct {
	ID                uuid.UUID                    `json:"id"`
	ProblemID         uuid.UUID                    `json:"problem_id"`
	Status            string                       `json:"status"`
	StatusDescription string                       `json:"status_description"`
	Passed            bool                         `json:"passed"`
	Cases             []submissions.TestCaseResult `json:"cases"`
	CreatedAt         time.Time                    `json:"created_at"`
}

// submissionCreator is the repository+grading call the create-submission
// handler depends on. The closure captures the pool, storage client, and
// Judge0 client, keeping the handler testable without live infrastructure.
type submissionCreator func(ctx context.Context, userID string, problemID uuid.UUID, files []submissions.CandidateFile) (*submissions.Submission, error)

func CreateSubmissionHandler(creator submissionCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := authMiddleware.UserIDFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		var req createSubmissionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if req.ProblemID == uuid.Nil {
			http.Error(w, "problem_id is required", http.StatusBadRequest)
			return
		}

		files := make([]submissions.CandidateFile, len(req.Files))
		for i, f := range req.Files {
			files[i] = submissions.CandidateFile{Path: f.Path, Content: f.Content}
		}

		sub, err := creator(r.Context(), userID, req.ProblemID, files)
		if err != nil {
			switch {
			case errors.Is(err, problems.ErrNotFound):
				http.Error(w, "problem not found", http.StatusNotFound)
			case errors.Is(err, submissions.ErrInvalidFile):
				http.Error(w, err.Error(), http.StatusBadRequest)
			case errors.Is(err, submissions.ErrGradingUnavailable):
				zap.L().Error("grading unavailable", zap.Error(err))
				http.Error(w, "grading service unavailable, please resubmit", http.StatusBadGateway)
			default:
				zap.L().Error("create submission failed", zap.Error(err))
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(createSubmissionResponse{
			ID:                sub.ID,
			ProblemID:         sub.ProblemID,
			Status:            sub.Result.Status,
			StatusDescription: sub.Result.StatusDescription,
			Passed:            sub.Result.Passed,
			Cases:             sub.Result.Cases,
			CreatedAt:         sub.CreatedAt,
		}); err != nil {
			zap.L().Error("encoding create submission response", zap.Error(err))
		}
	}
}
