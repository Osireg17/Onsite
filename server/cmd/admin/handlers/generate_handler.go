package handlers

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/generator"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"go.uber.org/zap"
)

// runStarter asks the generator service to queue a run (generator.Client's
// StartRun in production), kept as a function type so the handler is
// testable without a live generator.
type runStarter func(ctx context.Context) (generator.StartResult, error)

type StartGenerationInput struct{}

type StartGenerationResponse struct {
	ID     uuid.UUID `json:"id" format:"uuid" doc:"The queued run; follow its progress in the runs list."`
	Status string    `json:"status"`
}

type StartGenerationOutput struct {
	Body StartGenerationResponse
}

func StartGenerationHandler(start runStarter) func(context.Context, *StartGenerationInput) (*StartGenerationOutput, error) {
	return func(ctx context.Context, _ *StartGenerationInput) (*StartGenerationOutput, error) {
		result, err := start(ctx)
		if err != nil {
			logging.FromContext(ctx).Error("admin start generation failed", zap.Error(err))
			return nil, huma.Error500InternalServerError(serverError)
		}
		if result.AlreadyActive {
			return nil, huma.Error409Conflict("a generation run is already active")
		}
		return &StartGenerationOutput{Body: StartGenerationResponse{
			ID:     result.RunID,
			Status: string(result.Status),
		}}, nil
	}
}
