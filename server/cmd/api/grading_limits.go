package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/osiobomighie/onsite/server/cmd/api/handlers"
)

const (
	envGradingRatePerMinute = "GRADING_RATE_LIMIT_PER_MINUTE"
	envGradingMaxInFlight   = "GRADING_MAX_IN_FLIGHT"
)

// gradingLimitsFromEnv reads the Judge0-protecting limits, falling back to
// handlers.DefaultGradingLimits for any variable that is unset or empty. A
// value that is not a positive integer is an error rather than a silent
// fallback: 0 would reject every request, and a typo should fail the deploy,
// not quietly run with a different limit than the operator intended.
func gradingLimitsFromEnv(getenv func(string) string) (handlers.GradingLimits, error) {
	limits := handlers.DefaultGradingLimits
	limits.Window = time.Minute

	var err error
	if limits.RequestsPerWindow, err = positiveIntEnv(getenv, envGradingRatePerMinute, limits.RequestsPerWindow); err != nil {
		return handlers.GradingLimits{}, err
	}
	if limits.MaxInFlight, err = positiveIntEnv(getenv, envGradingMaxInFlight, limits.MaxInFlight); err != nil {
		return handlers.GradingLimits{}, err
	}
	return limits, nil
}

func positiveIntEnv(getenv func(string) string, name string, fallback int) (int, error) {
	raw := getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", name, raw)
	}
	return n, nil
}
