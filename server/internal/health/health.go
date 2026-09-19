// Package health provides the process liveness and dependency readiness
// handlers shared by the API and generator deployables.
package health

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const readinessTimeout = 2 * time.Second

// Check verifies one dependency is usable before the readiness deadline.
type Check func(context.Context) error

// LivenessHandler proves only that this process can serve HTTP. It deliberately
// has no dependency checks so a transient outage cannot create a restart loop.
func LivenessHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// ReadinessHandler returns non-200 when any required dependency cannot be
// checked within a bounded deadline.
func ReadinessHandler(checks ...Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		for _, check := range checks {
			if err := check(ctx); err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"unavailable"}`))
				return
			}
		}
		LivenessHandler(w, r)
	}
}

// PostgresCheck performs the minimum query that proves the pool can serve a
// query, rather than merely proving the process constructed a pool object.
func PostgresCheck(pool *pgxpool.Pool) Check {
	return func(ctx context.Context) error {
		var one int
		return pool.QueryRow(ctx, "SELECT 1").Scan(&one)
	}
}
