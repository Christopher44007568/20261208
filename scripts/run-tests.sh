#!/usr/bin/env bash
# Full local verification: Go unit tests, Node policy tests, Go<->JS e2e.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "== Go vet + tests =="
go vet ./...
go test ./...

echo "== Node policy engine tests =="
node --test 'web/test/*.test.mjs'

echo "== Go mock API end-to-end (retry + concurrency isolation) =="
node scripts/e2e-mock-retry.mjs

echo "All checks passed."
