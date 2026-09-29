package main

import (
	"testing"
	"time"

	"github.com/osiobomighie/onsite/server/cmd/api/handlers"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestGradingLimitsFromEnv_DefaultsWhenUnset(t *testing.T) {
	got, err := gradingLimitsFromEnv(env(nil))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != handlers.DefaultGradingLimits {
		t.Errorf("expected defaults %+v, got %+v", handlers.DefaultGradingLimits, got)
	}
}

func TestGradingLimitsFromEnv_OverridesFromEnv(t *testing.T) {
	got, err := gradingLimitsFromEnv(env(map[string]string{
		"GRADING_RATE_LIMIT_PER_MINUTE": "45",
		"GRADING_MAX_IN_FLIGHT":         "120",
	}))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.RequestsPerWindow != 45 || got.MaxInFlight != 120 || got.Window != time.Minute {
		t.Errorf("unexpected limits %+v", got)
	}
}

func TestGradingLimitsFromEnv_RejectsInvalidValues(t *testing.T) {
	for _, name := range []string{"GRADING_RATE_LIMIT_PER_MINUTE", "GRADING_MAX_IN_FLIGHT"} {
		for _, bad := range []string{"0", "-3", "ten", "1.5"} {
			if _, err := gradingLimitsFromEnv(env(map[string]string{name: bad})); err == nil {
				t.Errorf("%s=%q: expected an error", name, bad)
			}
		}
	}
}
