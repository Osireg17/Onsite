package agents

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/observability/langfuse"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

const titleBackfillAgentTraceName = "title-backfill-agent"

//go:embed prompts/title_backfill.md
var titleBackfillAgentSystemPrompt string

type titleBackfillOutput struct {
	Title string `json:"title"`
}

// GenerateTitleForSpec asks the model for a short problem title given only an
// already-generated (and QA-passed) spec file's content. It exists
// separately from GenerateReference for the one-off backfill command that
// titles problems predating the title field: unlike GenerateReference, it
// must not regenerate the problem's code, only derive a title from what
// already exists.
//
// Constraints:
//   - Returned title is non-empty and at most maxTitleLength characters.
//
// Signals:
//   - Model never produces a valid title within maxShapeRetries attempts →
//     error.
//   - Any error from generation.GenerateStructured is returned as-is.
func GenerateTitleForSpec(ctx context.Context, model provider.LanguageModel, specContent string) (string, error) {
	basePrompt := fmt.Sprintf("<spec>\n%s\n</spec>", specContent)
	currentPrompt := basePrompt

	tracing := langfuse.WithTracing(
		langfuse.TraceName(titleBackfillAgentTraceName),
		langfuse.SessionID(logging.CorrelationID(ctx)),
		langfuse.Environment(logging.Environment()),
		langfuse.OnFlushError(func(err error) {
			logging.FromContext(ctx).Error("langfuse: flush error", zap.Error(err))
		}),
	)
	system := goai.WithSystem(titleBackfillAgentSystemPrompt)

	for attempt := 1; attempt <= maxShapeRetries; attempt++ {
		result, err := generation.GenerateStructured[titleBackfillOutput](ctx, model, currentPrompt, system, tracing)
		if err != nil {
			return "", err
		}

		title := strings.TrimSpace(result.Title)
		if title == "" {
			currentPrompt = fmt.Sprintf("%s\n\nYour previous response did not include a non-empty title. Respond again with a title.", basePrompt)
			continue
		}
		if len(title) > maxTitleLength {
			currentPrompt = fmt.Sprintf("%s\n\nYour previous response's title exceeded %d characters. Respond again with a shorter title.", basePrompt, maxTitleLength)
			continue
		}

		return title, nil
	}

	return "", fmt.Errorf("agents: gave up producing a valid title after %d attempts", maxShapeRetries)
}
