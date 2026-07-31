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

Four things need to be running: Postgres, the `api` server, the `generator` worker, and the `web` frontend.

**1. Postgres (Docker):**

```sh
docker run --rm -d --name onsite-postgres \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=onsite \
  -p 5432:5432 postgres:16-alpine

DATABASE_URL="postgres://postgres:postgres@localhost:5432/onsite?sslmode=disable" make migrate-up
```

**2. `api` (from `/server`):**

```sh
cd server
go run ./cmd/api
```

**3. `generator` (from `/server`):**

```sh
cd server
go run ./cmd/generator
```

**4. `web` (from `/web`):**

```sh
cd web
yarn install
yarn dev
```
