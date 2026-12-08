#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "== sync generated browser sample data =="
node scripts/sync-sample-data.mjs

echo "== Node engine/history/tree/api tests =="
npm test

echo "== Go vet and tests =="
gofmt -w main.go internal
go vet ./...
go test ./...

echo "== Go<->JS end-to-end stub/retry/cancel/save =="
npm run e2e

echo "All checks passed."
