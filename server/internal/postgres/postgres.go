// Package postgres provides the shared connection pool to the project's
// Postgres database (Railway), used by both api and generator.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool builds a connection pool against connString (e.g. DATABASE_URL)
// and verifies it's reachable before returning, so a bad connection string
// or unreachable database fails at startup rather than on the first query.
func NewPool(ctx context.Context, connString string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return nil, fmt.Errorf("postgres: parsing connection config: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: connecting to database: %w", err)
	}

	return pool, nil
}
