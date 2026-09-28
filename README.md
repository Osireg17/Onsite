# Onsite

## Service health checks

`/live` (and the temporary compatibility alias `/health`) checks only whether a
process can serve HTTP. Configure Railway health checks to call `/ready`:
the API and admin services check Postgres, the generator checks Postgres plus
River, and the public webserver proxies API readiness.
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

Five things need to be running: Postgres, the `api` server, the `generator` worker, the `admin` server, and the `web` frontend — plus migrations applied against Postgres before `api`/`generator`/`admin` will work.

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

`generator` runs as a server, not a one-shot script: it starts an HTTP endpoint and a `river` worker, then waits. Generation only happens once something calls `POST /generate` (e.g. the `admin` service, which the admin page's "create questions" button will call).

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
The generator's endpoints are unauthenticated by design: it has no auth surface and
is only reachable on the private network. Browsers reach it through `admin`, which
is authenticated (see below).

**5. `admin` (from `/server`):**

`admin` is the operator-facing API: it lists every problem and generation run (reading Postgres directly) and starts generation runs by calling the generator's `POST /generate`. Every route requires a Clerk session whose user ID is in `ADMIN_USER_IDS`; everyone else gets `403`.

It refuses to start if any of these is missing or malformed:

| Variable | Purpose |
|---|---|
| `CLERK_SECRET_KEY` | verifies session JWTs |
| `DATABASE_URL` | same Postgres as `api`/`generator` |
| `GENERATOR_URL` | absolute URL of the generator, e.g. `http://localhost:3001` |
| `ADMIN_USER_IDS` | comma-separated Clerk user IDs allowed in (whitespace and empty entries are ignored; must list at least one) |

`PORT` defaults to `3002`; `ENABLE_API_DOCS=true` serves its docs.

```sh
cd server
set -a && source ../.env && set +a
go run ./cmd/admin
```

**6. `web` (from `/web`):**

```sh
cd web
yarn install
yarn dev
```

## API contract

The Go handlers are the source of truth for the API. [huma](https://huma.rocks)
derives the OpenAPI spec (`openapi.yaml`) from each handler's input and output
structs, and the frontend's types and client are generated from that spec, so a
backend change the frontend doesn't match is a compile error, not a runtime
surprise.

```
Go handler structs  ->  openapi.yaml        ->  web/src/lib/api-schema.gen.ts
   (you edit)           openapi-admin.yaml  ->  web/src/lib/admin-schema.gen.ts
                          (generated)             (generated)
```

There are two contracts because there are two APIs: `api` (candidates, reached
through the web server's `/api/*` proxy, client `useApiClient()`) and `admin`
(operators, `/admin-api/*`, client `useAdminClient()`).

After changing any handler's input/output types (or adding an endpoint):

```sh
make generate   # regenerate both specs and both TS schemas
```

The generated files are committed. `make hooks` (once per clone) installs a
pre-push hook that fails if they're stale, and CI runs the same check
(`scripts/check-generated.sh`).

Adding an endpoint:

1. Write the handler in `server/cmd/api/handlers/` (or `server/cmd/admin/handlers/` for an operator endpoint) with typed input/output structs.
2. Register it in `Register` (`api.go`) through `middleware.Secure(...)`. Auth is opt-in per
   operation; `TestEveryOperationDeclaresSecurity` fails if you forget.
3. Wire its data-access closure into `Deps` and `cmd/api/main.go`.
4. Give slice fields `nullable:"false"` and uuid fields `format:"uuid"` so the
   generated TS types are `T[]` and `UUID`.
5. `make generate`, then call it from the frontend through `useApiClient()`
   (`web/src/lib/api.ts`); paths, params and responses are type-checked.

Errors are RFC 9457 `application/problem+json`; the frontend's `unwrap()` turns
them into an `ApiError`. Request validation failures are `422`.

To browse the docs locally, set `ENABLE_API_DOCS=true` and open `/docs` on the
API (`/api/docs` through the Vite proxy). They're off in production.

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
