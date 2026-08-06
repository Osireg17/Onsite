// Package generation wraps the GoAI SDK to provide structured-output LLM
// calls with self-correcting retries for schema/decode failures.
package generation

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
)

// maxRepairAttempts bounds how many times we feed a malformed response back
// to the model before giving up. A bad API key is never retried — no number
// of attempts fixes a config error, so that path fails on the first call.
const maxRepairAttempts = 3

// GenerateStructured calls model with prompt and decodes the response into
// T. If the model's response fails to parse against T's schema, the error
// is fed back to the model so it can correct itself, up to
// maxRepairAttempts total attempts.
func GenerateStructured[T any](ctx context.Context, model provider.LanguageModel, prompt string) (T, error) {
	currentPrompt := prompt
	var lastErr error

	for attempt := 1; attempt <= maxRepairAttempts; attempt++ {
		result, err := goai.GenerateObject[T](ctx, model, goai.WithPrompt(currentPrompt))
		if err == nil {
			return result.Object, nil
		}

		var apiErr *goai.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 401 {
			var zero T
			return zero, fmt.Errorf("openai: invalid or missing API key: %w", err)
		}

		lastErr = err
		log.Printf("generation: attempt %d/%d failed to decode structured output: %v", attempt, maxRepairAttempts, err)
		currentPrompt = repairPrompt(prompt, err)
	}

	var zero T
	return zero, fmt.Errorf("generation: gave up after %d attempts, last error: %w", maxRepairAttempts, lastErr)
}

// repairPrompt asks the model to correct a response that failed to decode,
// giving it the original request plus the reason its last attempt failed.
func repairPrompt(originalPrompt string, decodeErr error) string {
	return fmt.Sprintf(
		"%s\n\nYour previous response could not be parsed: %s\nRespond again with output that matches the required schema exactly.",
		originalPrompt, decodeErr.Error(),
	)
}
