package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	authMiddleware "github.com/osiobomighie/onsite/server/internal/middleware"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

var validDifficulties = map[string]bool{
	string(generation.DifficultyEasy):   true,
	string(generation.DifficultyMedium): true,
	string(generation.DifficultyHard):   true,
}

var validDomains = map[string]bool{
	string(generation.DomainFintech):      true,
	string(generation.DomainHealthcare):   true,
	string(generation.DomainEcommerce):    true,
	string(generation.DomainLogistics):    true,
	string(generation.DomainSocialMedia):  true,
	string(generation.DomainEdtech):       true,
	string(generation.DomainTravel):       true,
	string(generation.DomainHRRecruiting): true,
	string(generation.DomainRealEstate):   true,
	string(generation.DomainDevToolsSaaS): true,
}

// parseListParams extracts and validates the difficulty, domain, limit, and
// offset query params from r. Absent params use their defaults (limit=20,
// offset=0, no filter). Returns an error for any invalid value so the caller
// can respond 400 without knowing the validation rules.
func parseListParams(r *http.Request) (problems.ListParams, error) {
	params := problems.ListParams{
		Limit:  20,
		Offset: 0,
	}

	q := r.URL.Query()

	if d := q.Get("difficulty"); d != "" {
		if !validDifficulties[d] {
			return params, fmt.Errorf("invalid difficulty %q: must be easy, medium, or hard", d)
		}
		params.Difficulty = &d
	}

	if dom := q.Get("domain"); dom != "" {
		if !validDomains[dom] {
			return params, fmt.Errorf("invalid domain %q", dom)
		}
		params.Domain = &dom
	}

	if l := q.Get("limit"); l != "" {
		v, err := strconv.Atoi(l)
		if err != nil || v <= 0 || v > 100 {
			return params, fmt.Errorf("invalid limit %q: must be an integer between 1 and 100", l)
		}
		params.Limit = v
	}

	if o := q.Get("offset"); o != "" {
		v, err := strconv.Atoi(o)
		if err != nil || v < 0 {
			return params, fmt.Errorf("invalid offset %q: must be a non-negative integer", o)
		}
		params.Offset = v
	}

	return params, nil
}

// problemFetcher is the combined repository+storage call the get-problem
// handler depends on. The closure captures both the pool and storage client,
// keeping the handler testable without live infrastructure.
type problemFetcher func(ctx context.Context, id uuid.UUID, language string) (*getProblemResponse, error)

type getProblemResponse struct {
	ID         uuid.UUID              `json:"id"`
	Domain     string                 `json:"domain"`
	Difficulty string                 `json:"difficulty"`
	TaskTypes  string                 `json:"task_types"`
	Title      string                 `json:"title"`
	Language   string                 `json:"language"`
	Files      []problems.ProblemFile `json:"files"`
}

func getProblemHandler(fetcher problemFetcher) http.HandlerFunc {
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

// problemLister is the repository call the handler depends on. Using a
// function type rather than the pool directly keeps the handler testable
// without a live database.
type problemLister func(ctx context.Context, params problems.ListParams) ([]problems.Problem, int, error)

type listProblemsResponse struct {
	Data   []problems.Problem `json:"data"`
	Total  int                `json:"total"`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
}

func listProblemsHandler(lister problemLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params, err := parseListParams(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		probs, total, err := lister(r.Context(), params)
		if err != nil {
			zap.L().Error("list problems failed", zap.Error(err))
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		resp := listProblemsResponse{
			Data:   probs,
			Total:  total,
			Limit:  params.Limit,
			Offset: params.Offset,
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			zap.L().Error("encoding list problems response", zap.Error(err))
		}
	}
}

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

func createSubmissionHandler(creator submissionCreator) http.HandlerFunc {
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
