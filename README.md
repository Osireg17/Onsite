# Onsite
A LeetCode-style practice platform for codebase-orientation interviews: pick a problem, get dropped straight into an editor with a small multi-file codebase, fix/implement/extend against a read-only visible test suite, run tests, done. 

## Linting

**Go (`/server`):**

```sh
cd server
gofmt -l .          # check formatting
golangci-lint run ./...
```

**TypeScript (`/web`):**

```sh
cd web
yarn lint            # eslint
yarn format:check    # prettier --check
```

## Running locally

Four things need to be running: Postgres, the `api` server, the `generator` worker, and the `web` frontend — plus migrations applied against Postgres before `api`/`generator` will work.

**1. Postgres (Docker):**

If `onsite-postgres` isn't already running:

```sh
docker run --rm -d --name onsite-postgres \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=onsite \
  -p 5432:5432 postgres:16-alpine
```

**2. Apply migrations — every time you start the stack, even if the container was already running:**

`make migrate-up` and `river migrate-up` are both idempotent (they track applied versions and no-op if there's nothing new), so it's always safe and cheap to re-run these rather than assume an already-running container has the current schema:

```sh
DATABASE_URL="postgres://postgres:postgres@localhost:5432/onsite?sslmode=disable" make migrate-up

# river (job queue) manages its own schema separately from golang-migrate above.
# Install the CLI once: go install github.com/riverqueue/river/cmd/river@latest
river migrate-up --database-url "postgres://postgres:postgres@localhost:5432/onsite?sslmode=disable"
```

**3. `api` (from `/server`):**

```sh
cd server
go run ./cmd/api
```

**4. `generator` (from `/server`):**

`generator` runs as a server, not a one-shot script: it starts an HTTP endpoint and a `river` worker, then waits. Generation only happens once something calls `POST /generate` (e.g. the admin "create questions" button in `web`).

It calls out to an LLM provider and (optionally) Langfuse, so it needs the repo-root `.env` loaded — see `.env.example`:

```sh
cd server
set -a && source ../.env && set +a
go run ./cmd/generator
```

Trigger a generation run once it's up:

```sh
curl -i -X POST http://localhost:3001/generate
```

Returns `202 Accepted` with a generation run ID and status URL. Only one
generation run can be queued or running at once; a concurrent request returns
`409 Conflict` with the active run's ID and status URL.

Inspect a run at any point with the URL returned from `POST /generate`:

```sh
curl -i http://localhost:3001/generate/<run-id>
```

The response reports `queued`, `running`, `succeeded`, `rejected`, or
`failed`. Rejected runs include QA reasons and categories; failed runs include
the pipeline or infrastructure error. Rejected generated files are not stored.
Both generator endpoints are temporarily unauthenticated until Clerk is added.

**5. `web` (from `/web`):**

```sh
cd web
yarn install
yarn dev
```

## Testing

**Go (`/server`):**

```sh
cd server
go test ./...
```

**Integration tests:** exercise the full generation pipeline (`GeneratePipeline`: reference implementation, then transform and test-suite concurrently, then the QA harness against Judge0) against a real model. They're excluded from `go test ./...` via the `integration` build tag — slow, cost real API spend, and produce non-deterministic output. Requires `OPENAI_API_KEY` and `JUDGE0_API_KEY` (see step 3 above):

```sh
cd server
set -a && source ../.env && set +a
go test -tags=integration ./internal/agents/... -run TestGenerationPipeline_Integration -v
```

Add `-race` to also check the concurrent transform/test-suite fan-out:

```sh
go test -race -tags=integration ./internal/agents/... -run TestGenerationPipeline_Integration -v
```
