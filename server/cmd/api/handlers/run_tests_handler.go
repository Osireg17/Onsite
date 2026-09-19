package handlers

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

type RunTestsRequest struct {
	ProblemID uuid.UUID        `json:"problem_id" format:"uuid"`
	Files     []SubmissionFile `json:"files" nullable:"false"`
}

type RunTestsResponse struct {
	Status            string                       `json:"status"`
	StatusDescription string                       `json:"status_description"`
	Passed            bool                         `json:"passed"`
	Cases             []submissions.TestCaseResult `json:"cases" nullable:"false"`
}

type RunTestsInput struct {
	Body RunTestsRequest
}

type RunTestsOutput struct {
	Body RunTestsResponse
}

type runner func(ctx context.Context, problemID uuid.UUID, files []submissions.CandidateFile) (*submissions.GradeResult, error)

func RunTestsHandler(run runner) func(context.Context, *RunTestsInput) (*RunTestsOutput, error) {
	return func(ctx context.Context, in *RunTestsInput) (*RunTestsOutput, error) {
		req := in.Body
		if req.ProblemID == uuid.Nil {
			return nil, huma.Error400BadRequest("problem_id is required")
		}

		files := make([]submissions.CandidateFile, len(req.Files))
		for i, f := range req.Files {
			files[i] = submissions.CandidateFile{Path: f.Path, Content: f.Content}
		}

		result, err := run(ctx, req.ProblemID, files)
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
				return nil, huma.Error502BadGateway("grading service unavailable, please retry")
			default:
				logging.FromContext(ctx).Error("run tests failed", zap.Error(err))
				return nil, huma.Error500InternalServerError("internal server error")
			}
		}

		cases := result.Cases
		if cases == nil {
			cases = []submissions.TestCaseResult{}
		}

		return &RunTestsOutput{Body: RunTestsResponse{
			Status:            result.Status,
			StatusDescription: result.StatusDescription,
			Passed:            result.Passed,
			Cases:             cases,
		}}, nil
	}
}
