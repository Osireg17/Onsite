package handlers

import (
	"context"
	"errors"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	authMiddleware "github.com/osiobomighie/onsite/server/internal/middleware"

	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

type SubmissionFile struct {
	Path    string `json:"path" doc:"File path relative to the problem root."`
	Content string `json:"content"`
}

type CreateSubmissionRequest struct {
	ProblemID uuid.UUID        `json:"problem_id" format:"uuid"`
	Files     []SubmissionFile `json:"files" nullable:"false"`
}

type CreateSubmissionResponse struct {
	ID                uuid.UUID                    `json:"id" format:"uuid"`
	ProblemID         uuid.UUID                    `json:"problem_id" format:"uuid"`
	Status            string                       `json:"status"`
	StatusDescription string                       `json:"status_description"`
	Passed            bool                         `json:"passed"`
	Cases             []submissions.TestCaseResult `json:"cases" nullable:"false"`
	CreatedAt         time.Time                    `json:"created_at"`
}

type CreateSubmissionInput struct {
	Body CreateSubmissionRequest
}

type CreateSubmissionOutput struct {
	Body CreateSubmissionResponse
}

// submissionCreator is the repository+grading call the create-submission
// handler depends on. The closure captures the pool, storage client, and
// Judge0 client, keeping the handler testable without live infrastructure.
type submissionCreator func(ctx context.Context, userID string, problemID uuid.UUID, files []submissions.CandidateFile) (*submissions.Submission, error)

func CreateSubmissionHandler(creator submissionCreator) func(context.Context, *CreateSubmissionInput) (*CreateSubmissionOutput, error) {
	return func(ctx context.Context, in *CreateSubmissionInput) (*CreateSubmissionOutput, error) {
		userID, ok := authMiddleware.UserIDFromContext(ctx)
		if !ok {
			return nil, huma.Error401Unauthorized("unauthorized")
		}
		req := in.Body
		if req.ProblemID == uuid.Nil {
			return nil, huma.Error400BadRequest("problem_id is required")
		}

		files := make([]submissions.CandidateFile, len(req.Files))
		for i, f := range req.Files {
			files[i] = submissions.CandidateFile{Path: f.Path, Content: f.Content}
		}

		sub, err := creator(ctx, userID, req.ProblemID, files)
		if err != nil {
			switch {
			case errors.Is(err, problems.ErrNotFound):
				return nil, huma.Error404NotFound("problem not found")
			case errors.Is(err, submissions.ErrInvalidFile):
				return nil, huma.Error400BadRequest(err.Error())
			case errors.Is(err, submissions.ErrGradingTimedOut):
				logging.FromContext(ctx).Error("grading timed out", zap.Error(err))
				return nil, huma.Error502BadGateway("tests took too long to run")
			case errors.Is(err, submissions.ErrGradingUnavailable):
				logging.FromContext(ctx).Error("grading unavailable", zap.Error(err))
				return nil, huma.Error502BadGateway("grading service unavailable, please resubmit")
			default:
				logging.FromContext(ctx).Error("create submission failed", zap.Error(err))
				return nil, huma.Error500InternalServerError("internal server error")
			}
		}

		cases := sub.Result.Cases
		if cases == nil {
			cases = []submissions.TestCaseResult{}
		}

		return &CreateSubmissionOutput{Body: CreateSubmissionResponse{
			ID:                sub.ID,
			ProblemID:         sub.ProblemID,
			Status:            sub.Result.Status,
			StatusDescription: sub.Result.StatusDescription,
			Passed:            sub.Result.Passed,
			Cases:             cases,
			CreatedAt:         sub.CreatedAt,
		}}, nil
	}
}
