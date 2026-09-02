// Package config loads local development configuration from a .env.dev file
// into the process environment. It exists so cmd/api and cmd/generator can be
// started directly (`go run ./cmd/api`, or by `railway dev`) without the caller
// having to `source` the file first.
package config

import (
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

// LoadDotenv loads the repo-root .env.dev file into the process environment, if
// one is found. It must be called once at process start, before logging.Init
// and before any os.Getenv.
//
// A missing file is deliberately not fatal: Railway deploys have no .env.dev
// (it's gitignored), they inject configuration directly. godotenv.Load also
// never overrides a variable that is already set, so values injected by
// `railway dev` (e.g. its rewritten DATABASE_URL pointing at the local Postgres
// container) still take precedence over the file. .env.prod is never loaded
// here — it's a reference copy of the production key set only.
func LoadDotenv() {
	// TODO(human): pick the .env.dev lookup path(s).
	//
	// The established convention (README, integration tests) is that Go
	// commands run with the working directory set to `server/`, so the file
	// lives at `../.env.dev`. `railway dev` runs the configured command from
	// that same `server/` directory.
	//
	// Call godotenv.Load(...) with the path(s) you choose. If it returns an
	// error, log it at debug level via zap.L().Debug(...) and return — do not
	// propagate it. Keep the zap import used or drop it.
	_ = godotenv.Load
	_ = zap.L
}
