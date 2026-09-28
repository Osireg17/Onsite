#!/bin/sh
set -eu

cd "$(dirname "$0")/.."

GENERATED="openapi.yaml openapi-admin.yaml web/src/lib/api-schema.gen.ts web/src/lib/admin-schema.gen.ts"

make generate

if [ -n "$(git status --porcelain -- $GENERATED)" ]; then
  echo >&2
  echo "The generated API contract is out of date with the Go handlers." >&2
  echo "Run 'make generate' and commit the result:" >&2
  git --no-pager status --short -- $GENERATED >&2
  exit 1
fi

echo "API contract is up to date."
