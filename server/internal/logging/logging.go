// Package logging configures the process-wide zap logger used by both
// cmd/api and cmd/generator, and installs it as zap's global logger so any
// package can log via zap.L() without threading a logger through.
package logging

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type contextKey struct{}

type correlationContext struct {
	id     uuid.UUID
	logger *zap.Logger
}

const CorrelationIDHeader = "X-Correlation-ID"

// Init builds a zap logger appropriate for APP_ENV and installs it as the
// global logger (zap.L() / zap.S()). APP_ENV=production selects structured
// JSON output; anything else, including unset, selects human-readable
// development output. Call once at process startup, before any logging.
//
// Side effects:
// - Replaces zap's global logger for the lifetime of the process.
func Init() (*zap.Logger, error) {
	var logger *zap.Logger
	var err error

	if Environment() == "production" {
		logger, err = zap.NewProduction()
	} else {
		logger, err = zap.NewDevelopment()
	}
	if err != nil {
		return nil, err
	}

	zap.ReplaceGlobals(logger)
	return logger, nil
}

// Environment returns APP_ENV, defaulting to "development" when unset. This
// is the single source of truth other packages (e.g. Langfuse tracing) read
// to distinguish deployment stages, so it stays consistent with Init's own
// dev/production split.
func Environment() string {
	env := os.Getenv("APP_ENV")
	if env == "" {
		return "development"
	}
	return env
}

// WithCorrelationID attaches a generated request/run identifier and its scoped
// logger to ctx. The logger is context-local so concurrent requests cannot
// leak fields into one another through zap's process-wide global logger.
func WithCorrelationID(ctx context.Context, correlationID uuid.UUID) context.Context {
	return context.WithValue(ctx, contextKey{}, correlationContext{
		id:     correlationID,
		logger: zap.L().With(zap.String("correlation_id", correlationID.String())),
	})
}

// WithLogger replaces the scoped logger while retaining its correlation ID.
// Workers use it to add durable job fields that downstream calls must inherit.
func WithLogger(ctx context.Context, logger *zap.Logger) context.Context {
	if value, ok := ctx.Value(contextKey{}).(correlationContext); ok {
		value.logger = logger
		return context.WithValue(ctx, contextKey{}, value)
	}
	return context.WithValue(ctx, contextKey{}, correlationContext{logger: logger})
}

// FromContext returns the scoped logger when one exists, otherwise zap's
// process-wide logger for process-lifecycle logs that have no request context.
func FromContext(ctx context.Context) *zap.Logger {
	if value, ok := ctx.Value(contextKey{}).(correlationContext); ok {
		return value.logger
	}
	return zap.L()
}

// CorrelationID returns the identifier installed by WithCorrelationID, or an
// empty string for work that did not originate from a correlated request.
func CorrelationID(ctx context.Context) string {
	if value, ok := ctx.Value(contextKey{}).(correlationContext); ok {
		return value.id.String()
	}
	return ""
}

// CorrelationUUID returns the generated identifier stored in ctx.
func CorrelationUUID(ctx context.Context) (uuid.UUID, bool) {
	value, ok := ctx.Value(contextKey{}).(correlationContext)
	return value.id, ok
}

// CorrelateHTTP creates an identifier at this service boundary, exposes it to
// callers, and records one structured completion log for every HTTP request.
func CorrelateHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		correlationID := uuid.New()
		ctx := WithCorrelationID(r.Context(), correlationID)
		w.Header().Set(CorrelationIDHeader, correlationID.String())

		started := time.Now()
		next.ServeHTTP(w, r.WithContext(ctx))
		FromContext(ctx).Info("http request completed",
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.Duration("duration", time.Since(started)),
		)
	})
}
