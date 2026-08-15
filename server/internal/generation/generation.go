// Package generation wraps the GoAI SDK to provide structured-output LLM
// calls with self-correcting retries for schema/decode failures.
package generation

import (
	"context"
	"errors"
	"fmt"

	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
)

// maxRepairAttempts bounds how many times we feed a malformed response back
// to the model before giving up. A bad API key is never retried — no number
// of attempts fixes a config error, so that path fails on the first call.
const maxRepairAttempts = 3

// GenerateStructured calls model with prompt and decodes the response into
// T. If the model's response fails to parse against T's schema, the error
// is fed back to the model so it can correct itself, up to
// maxRepairAttempts total attempts.
//
// Only decode/schema failures are retried. A cancelled or expired ctx, an
// invalid API key, and any other provider APIError (rate limits, 5xx —
// already retried internally by GoAI's own WithMaxRetries) all return
// immediately, since a repair prompt cannot fix any of them.
//
// opts are passed through to every underlying goai.GenerateObject call
// unchanged (e.g. langfuse.WithTracing(...)) — callers own naming their own
// tracing/observability options; this function does not set any itself.
func GenerateStructured[T any](ctx context.Context, model provider.LanguageModel, prompt string, opts ...goai.Option) (T, error) {
	currentPrompt := prompt
	var lastErr error

	for attempt := 1; attempt <= maxRepairAttempts; attempt++ {
		callOpts := append([]goai.Option{goai.WithPrompt(currentPrompt)}, opts...)
		result, err := goai.GenerateObject[T](ctx, model, callOpts...)
		if err == nil {
			return result.Object, nil
		}

		var zero T

		if ctx.Err() != nil {
			return zero, fmt.Errorf("generation: context ended before completion: %w", ctx.Err())
		}

		if _, ok := errors.AsType[*goai.ContextOverflowError](err); ok {
			// Not retryable: the prompt itself is too large for the model's
			// context window, and a repair prompt only grows it further.
			return zero, fmt.Errorf("generation: prompt exceeded model context window: %w", err)
		}

		if apiErr, ok := errors.AsType[*goai.APIError](err); ok {
			if apiErr.StatusCode == 401 {
				return zero, fmt.Errorf("openai: invalid or missing API key: %w", err)
			}
			// Any other APIError (429/5xx/etc.) has already been retried by
			// GoAI's own WithMaxRetries. Retrying it again here would just
			// hammer the provider a second time for something a repair
			// prompt can't fix — the model never got to respond.
			return zero, fmt.Errorf("generation: provider request failed: %w", err)
		}

		lastErr = err
		zap.L().Warn("generation: failed to decode structured output",
			zap.Int("attempt", attempt),
			zap.Int("max_attempts", maxRepairAttempts),
			zap.Error(err),
		)
		currentPrompt = repairPrompt(prompt, err)
	}

	var zero T
	return zero, fmt.Errorf("generation: gave up after %d attempts, last error: %w", maxRepairAttempts, lastErr)
}

// ReasoningEffortForDifficulty maps a sampled difficulty tier to the
// provider's reasoning_effort setting (see goai.WithProviderOptions), so
// harder problems get more of the model's reasoning budget spent on keeping
// the generated artifact internally consistent — rather than just asking for
// more content and hoping it holds together.
func ReasoningEffortForDifficulty(difficulty Difficulty) string {
	switch difficulty {
	case DifficultyEasy:
		return "low"
	case DifficultyMedium:
		return "medium"
	case DifficultyHard:
		return "high"
	default:
		return "medium"
	}
}

// repairPrompt asks the model to correct a response that failed to decode,
// giving it the original request plus the reason its last attempt failed.
func repairPrompt(originalPrompt string, decodeErr error) string {
	return fmt.Sprintf(
		"%s\n\nYour previous response could not be parsed: %s\nRespond again with output that matches the required schema exactly.",
		originalPrompt, decodeErr.Error(),
	)
}
