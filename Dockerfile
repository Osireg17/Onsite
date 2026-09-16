# Builds cmd/webserver: reverse-proxies /api to the Go api service and serves
# the built frontend. A Dockerfile (not Railpack) because this is the only
# service that needs both the Node and Go toolchains, and needs explicit
# control over where the build output lands relative to the runtime CWD.
FROM node:24-bookworm AS web-build
WORKDIR /app/web
COPY web/package.json web/yarn.lock web/.yarnrc.yml ./
RUN corepack enable && yarn install --immutable
COPY web/ ./
# Vite bakes these into the JS bundle at build time (import.meta.env), so they
# have to arrive as build ARGs — Railway injects service variables into a
# Dockerfile build only for ARGs explicitly declared here, not automatically.
ARG VITE_CLERK_PUBLISHABLE_KEY
ARG VITE_API_BASE_URL
RUN yarn build

FROM golang:1.26-bookworm AS server-build
WORKDIR /app/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN go build -o /out/webserver ./cmd/webserver

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=server-build /out/webserver ./webserver
COPY --from=web-build /app/web/dist ./web/dist
EXPOSE 8080
CMD ["./webserver"]
