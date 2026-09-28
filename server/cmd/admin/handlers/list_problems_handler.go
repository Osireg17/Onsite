package handlers

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

// problemLister is the repository call the handler depends on. Using a
// function type rather than the pool directly keeps the handler testable
// without a live database.
type problemLister func(ctx context.Context, params problems.ListParams) ([]problems.Problem, int, error)

type ListProblemsInput struct {
	Limit  int `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Page size."`
	Offset int `query:"offset" default:"0" minimum:"0" doc:"Number of problems to skip."`
}

// AdminProblem is the operator view of a problem. It has no per-user solved
// flag: the admin is not a candidate.
type AdminProblem struct {
	ID         uuid.UUID `json:"id" format:"uuid"`
	Domain     string    `json:"domain"`
	TaskTypes  string    `json:"task_types"`
	Difficulty string    `json:"difficulty"`
	Title      string    `json:"title"`
	CreatedAt  time.Time `json:"created_at"`
}

type ListProblemsResponse struct {
	Data   []AdminProblem `json:"data" nullable:"false"`
	Total  int            `json:"total" doc:"Total problems across all pages."`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}

type ListProblemsOutput struct {
	Body ListProblemsResponse
}

func ListProblemsHandler(lister problemLister) func(context.Context, *ListProblemsInput) (*ListProblemsOutput, error) {
	return func(ctx context.Context, in *ListProblemsInput) (*ListProblemsOutput, error) {
		// UserID is empty on purpose: it only feeds the solved flag, which
		// this view drops.
		probs, total, err := lister(ctx, problems.ListParams{Limit: in.Limit, Offset: in.Offset})
		if err != nil {
			logging.FromContext(ctx).Error("admin list problems failed", zap.Error(err))
			return nil, huma.Error500InternalServerError(serverError)
		}

		data := make([]AdminProblem, 0, len(probs))
		for _, p := range probs {
			data = append(data, AdminProblem{
				ID:         p.ID,
				Domain:     p.Domain,
				TaskTypes:  p.TaskTypes,
				Difficulty: p.Difficulty,
				Title:      p.Title,
				CreatedAt:  p.CreatedAt,
			})
		}

		return &ListProblemsOutput{Body: ListProblemsResponse{
			Data:   data,
			Total:  total,
			Limit:  in.Limit,
			Offset: in.Offset,
		}}, nil
	}
}
