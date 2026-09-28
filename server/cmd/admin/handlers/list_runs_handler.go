package handlers

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/generator"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"go.uber.org/zap"
)

// runLister is the store call the handler depends on (generator.ListRuns
// with the pool bound in), kept as a function type so the handler is testable
// without a live database.
type runLister func(ctx context.Context, limit, offset int) ([]generator.Run, int, error)

type ListRunsInput struct {
	Limit  int `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Page size."`
	Offset int `query:"offset" default:"0" minimum:"0" doc:"Number of runs to skip."`
}

// AdminRun is the operator view of one generation run. It is a separate type
// from generator.Run so the API contract doesn't shift when the store's
// struct does.
type AdminRun struct {
	ID            uuid.UUID  `json:"id" format:"uuid"`
	CorrelationID uuid.UUID  `json:"correlation_id" format:"uuid" doc:"Search the service logs for this to trace the run."`
	Status        string     `json:"status" enum:"queued,running,succeeded,rejected,failed"`
	Domain        *string    `json:"domain,omitempty" doc:"Sampled seed; absent until the run starts."`
	TaskTypes     *string    `json:"task_types,omitempty"`
	Difficulty    *string    `json:"difficulty,omitempty"`
	QAReasons     []string   `json:"qa_reasons" nullable:"false"`
	QACategories  []string   `json:"qa_categories" nullable:"false"`
	Failure       *string    `json:"failure,omitempty"`
	ProblemID     *uuid.UUID `json:"problem_id,omitempty" format:"uuid" doc:"The accepted problem, for succeeded runs."`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
}

type ListRunsResponse struct {
	Data   []AdminRun `json:"data" nullable:"false"`
	Total  int        `json:"total" doc:"Total runs across all pages."`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
}

type ListRunsOutput struct {
	Body ListRunsResponse
}

func ListRunsHandler(lister runLister) func(context.Context, *ListRunsInput) (*ListRunsOutput, error) {
	return func(ctx context.Context, in *ListRunsInput) (*ListRunsOutput, error) {
		runs, total, err := lister(ctx, in.Limit, in.Offset)
		if err != nil {
			logging.FromContext(ctx).Error("admin list runs failed", zap.Error(err))
			return nil, huma.Error500InternalServerError(serverError)
		}

		data := make([]AdminRun, 0, len(runs))
		for _, run := range runs {
			data = append(data, toAdminRun(run))
		}

		return &ListRunsOutput{Body: ListRunsResponse{
			Data:   data,
			Total:  total,
			Limit:  in.Limit,
			Offset: in.Offset,
		}}, nil
	}
}

func toAdminRun(run generator.Run) AdminRun {
	out := AdminRun{
		ID:            run.ID,
		CorrelationID: run.CorrelationID,
		Status:        string(run.Status),
		QAReasons:     append([]string{}, run.QAReasons...),
		QACategories:  make([]string, 0, len(run.QACategories)),
		Failure:       run.Failure,
		ProblemID:     run.ProblemID,
		CreatedAt:     run.CreatedAt,
		StartedAt:     run.StartedAt,
		FinishedAt:    run.FinishedAt,
	}
	for _, c := range run.QACategories {
		out.QACategories = append(out.QACategories, string(c))
	}
	if run.Seed != nil {
		domain, taskTypes, difficulty := string(run.Seed.Domain), string(run.Seed.TaskTypes), string(run.Seed.Difficulty)
		out.Domain, out.TaskTypes, out.Difficulty = &domain, &taskTypes, &difficulty
	}
	return out
}
