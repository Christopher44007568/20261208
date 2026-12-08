#!/usr/bin/env bash
# Full local verification for the CSP violation replayer.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "== gofmt =="
unformatted="$(gofmt -l main.go internal e2e 2>/dev/null || true)"
if [ -n "$unformatted" ]; then
  echo "未格式化的 Go 文件:"
  echo "$unformatted"
  echo "请运行: gofmt -w main.go internal"
  exit 1
fi

echo "== go vet =="
go vet ./...

echo "== go test =="
go test ./...

echo "== go build =="
go build ./...

echo "== API smoke =="
bash scripts/smoke.sh

echo
echo "All Go checks and API smoke passed."
echo "Optional browser e2e (needs playwright-core + Chromium): node e2e/ui-smoke.mjs"
