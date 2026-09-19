// Package handlers contains HTTP handlers shared by the API entrypoint.
package handlers

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/middleware"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/osiobomighie/onsite/server/internal/submissions"
	"go.uber.org/zap"
)

type submissionHistoryLister func(ctx context.Context, userID string, problemID uuid.UUID, limit, offset int) ([]submissions.HistoryItem, int, error)

type ListSubmissionHistoryInput struct {
	ProblemID uuid.UUID `path:"id" format:"uuid" doc:"Problem ID."`
	Limit     int       `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Page size."`
	Offset    int       `query:"offset" default:"0" minimum:"0" doc:"Number of attempts to skip."`
}

type ListSubmissionHistoryResponse struct {
	Data   []submissions.HistoryItem `json:"data" nullable:"false"`
	Total  int                       `json:"total" doc:"Total attempts for this problem, across all pages."`
	Limit  int                       `json:"limit"`
	Offset int                       `json:"offset"`
}

type ListSubmissionHistoryOutput struct {
	Body ListSubmissionHistoryResponse
}

// ListSubmissionHistoryHandler returns the current user's attempts for one
// problem without loading submitted files or detailed grading results.
func ListSubmissionHistoryHandler(lister submissionHistoryLister) func(context.Context, *ListSubmissionHistoryInput) (*ListSubmissionHistoryOutput, error) {
	return func(ctx context.Context, in *ListSubmissionHistoryInput) (*ListSubmissionHistoryOutput, error) {
		userID, ok := middleware.UserIDFromContext(ctx)
		if !ok {
			return nil, huma.Error401Unauthorized("unauthorized")
		}

		items, total, err := lister(ctx, userID, in.ProblemID, in.Limit, in.Offset)
		if err != nil {
			if errors.Is(err, problems.ErrNotFound) {
				return nil, huma.Error404NotFound("problem not found")
			}
			logging.FromContext(ctx).Error("list submission history failed", zap.Error(err))
			return nil, huma.Error500InternalServerError("internal server error")
		}
		if items == nil {
			items = []submissions.HistoryItem{}
		}

		return &ListSubmissionHistoryOutput{Body: ListSubmissionHistoryResponse{
			Data:   items,
			Total:  total,
			Limit:  in.Limit,
			Offset: in.Offset,
		}}, nil
	}
}
