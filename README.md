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

Local dev runs through Railway's `railway dev`: it brings up a Postgres container
that matches the `development` environment (image, extensions, version), injects
that environment's config, and launches `api` and `generator` as local commands.
`web` runs separately.

### Prerequisites

- Docker (running)
- [Railway CLI](https://docs.railway.com/cli) — `brew install railway`
- `mkcert` — only if you want `railway dev`'s HTTPS proxy; otherwise pass `--no-https`
- `migrate` (golang-migrate) and `river` CLIs:
  ```sh
  go install github.com/riverqueue/river/cmd/river@latest
  # golang-migrate: brew install golang-migrate
  ```

### One-time setup

**1. Link this directory to the Railway project's `development` environment:**

```sh
railway link          # select workspace → project → environment: development
```

**2. Configure how `railway dev` runs the code services:**

```sh
railway dev configure
# api:       command `go run ./cmd/api`        directory `server`  port 3000
# generator: command `go run ./cmd/generator`  directory `server`  port 3001
```

**3. Create `.env.dev` from `.env.example`** and fill it in. Bucket credentials
for the `development` environment:

```sh
railway bucket credentials -e development
```

Map its output into the `BUCKET_*` keys in `.env.dev` (`AWS_ENDPOINT_URL` →
`BUCKET_ENDPOINT`, `AWS_S3_BUCKET_NAME` → `BUCKET_NAME`, etc.). Add your Clerk,
OpenAI, Judge0 and Langfuse keys too. `api` and `generator` load `.env.dev`
automatically at startup (`internal/config`); no `source` needed.

`.env.prod` (also from `.env.example`) holds the production key set — keep it for
reference and for deliberate local runs against prod; nothing loads it
automatically.

### Each session

**1. Start the stack:**

```sh
railway dev up        # add --no-https to skip the Caddy/mkcert proxy
```

Postgres + proxy come up and both Go services start. `api` logs `api listening`
on `:3000`, `generator` logs `generator listening` on `:3001`.

**2. Apply migrations** — on first run and after any `railway dev clean` (both
commands are idempotent, so re-running is always safe):

```sh
# DATABASE_URL is the railway dev Postgres — check `docker ps` for the mapped port
# if it isn't 5432. Same URL for both commands.
DATABASE_URL="postgres://postgres:postgres@localhost:5432/railway?sslmode=disable" make migrate-up
river migrate-up --database-url "postgres://postgres:postgres@localhost:5432/railway?sslmode=disable"
```

**3. `web` (separate terminal, from `/web`):**

```sh
cd web
yarn install
yarn dev
```

### Triggering a generation run

`generator` runs as a server: it exposes an HTTP endpoint and a `river` worker,
then waits. Generation happens only when something calls `POST /generate` (e.g.
the admin "create questions" button in `web`).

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

## Testing

**Go (`/server`):**

```sh
cd server
go test ./...
```

**Integration tests:** exercise the full generation pipeline (`GeneratePipeline`: reference implementation, then transform and test-suite concurrently, then the QA harness against Judge0) against a real model. They're excluded from `go test ./...` via the `integration` build tag — slow, cost real API spend, and produce non-deterministic output. Requires `OPENAI_API_KEY` and `JUDGE0_API_KEY` in `.env.dev`:

```sh
cd server
set -a && source ../.env.dev && set +a
go test -tags=integration ./internal/agents/... -run TestGenerationPipeline_Integration -v
```

Add `-race` to also check the concurrent transform/test-suite fan-out:

```sh
go test -race -tags=integration ./internal/agents/... -run TestGenerationPipeline_Integration -v
```
