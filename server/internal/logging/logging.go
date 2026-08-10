// Package logging configures the process-wide zap logger used by both
// cmd/api and cmd/generator, and installs it as zap's global logger so any
// package can log via zap.L() without threading a logger through.
package logging

import (
	"os"

	"go.uber.org/zap"
)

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
