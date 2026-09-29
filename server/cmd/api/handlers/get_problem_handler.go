package handlers

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

// problemFetcher is the combined repository+storage call the get-problem
// handler depends on. The closure captures both the pool and storage client,
// keeping the handler testable without live infrastructure.
type problemFetcher func(ctx context.Context, id uuid.UUID, language string) (*GetProblemResponse, error)

type GetProblemResponse struct {
	ID         uuid.UUID              `json:"id" format:"uuid"`
	Domain     string                 `json:"domain"`
	Difficulty string                 `json:"difficulty"`
	TaskTypes  string                 `json:"task_types"`
	Title      string                 `json:"title"`
	Language   string                 `json:"language"`
	Files      []problems.ProblemFile `json:"files" nullable:"false"`
}

type GetProblemInput struct {
	ID       uuid.UUID `path:"id" format:"uuid" doc:"Problem ID."`
	Language string    `query:"language" default:"python" doc:"Language variant to return."`
}

type GetProblemOutput struct {
	Body GetProblemResponse
}

func GetProblemHandler(fetcher problemFetcher) func(context.Context, *GetProblemInput) (*GetProblemOutput, error) {
	return func(ctx context.Context, in *GetProblemInput) (*GetProblemOutput, error) {
		lang := in.Language
		if lang == "" {
			lang = "python"
		}

		resp, err := fetcher(ctx, in.ID, lang)
		if err != nil {
			if errors.Is(err, problems.ErrNotFound) {
				return nil, huma.Error404NotFound("problem not found")
			}
			if errors.Is(err, problems.ErrUnavailable) {
				logging.FromContext(ctx).Error("problem unavailable", zap.Error(err))
				return nil, huma.Error409Conflict("problem unavailable")
			}
			logging.FromContext(ctx).Error("get problem failed", zap.Error(err))
			return nil, huma.Error500InternalServerError("internal server error")
		}

		return &GetProblemOutput{Body: *resp}, nil
	}
}
