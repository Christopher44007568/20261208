#!/usr/bin/env bash
# End-to-end smoke test against a running server.
# Usage: BASE=http://localhost:8080/api bash scripts/smoke.sh
set -euo pipefail

BASE="${BASE:-http://localhost:8080/api}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

echo "== create session =="
SID=$(curl -fsS -X POST "$BASE/sessions" -H 'Content-Type: application/json' \
  -d @"$ROOT/testdata/sample.json" | jq -r .sessionId)
echo "session=$SID"

echo "== simulate full path =="
curl -fsS -X POST "$BASE/sessions/$SID/simulate" -H 'Content-Type: application/json' \
  -d '{"id":"live","variables":{"tries":0,"approved":false},"events":["submit","result","submit","result"]}' \
  | jq '{ok, endState, stoppedReason, path: [.steps[].stateId], hits: [.steps[] | select(.transitionId!=null) | .transitionId], vars: .variables}'

echo "== publish clean project =="
curl -fsS -o /dev/null -w "publish status: %{http_code}\n" \
  -X POST "$BASE/sessions/$SID/publish"

echo "== duplicate priority must block publish =="
jq '.transitions += [{"id":"dup","source":"draft","target":"review","event":"submit","priority":10,"actions":[],"isDefault":false}]' \
  "$ROOT/testdata/sample.json" > /tmp/smeditor-bad.json
curl -sS -X PUT "$BASE/sessions/$SID/project" -H 'Content-Type: application/json' \
  -d @/tmp/smeditor-bad.json > /dev/null
curl -sS -X POST "$BASE/sessions/$SID/publish" \
  | jq '{blocked, reason, codes: [.analysis.issues[].code]}'

echo "== import v1 legacy data =="
curl -fsS -X POST "$BASE/sessions/$SID/import" -H 'Content-Type: application/json' \
  -d @"$ROOT/testdata/legacy.json" \
  | jq '{migratedFrom: .import.migratedFrom, unmapped: [.import.unmappedActions[].legacyId], changed: .analysis.changedKeys}'

echo "== resolve unknown action (remove reference) =="
curl -fsS -X POST "$BASE/sessions/$SID/map-action" -H 'Content-Type: application/json' \
  -d '{"legacyId":"legacyLog","target":""}' \
  | jq '{unmapped: [.unmappedActions[].legacyId], publishable: .analysis.publishable}'

echo "== replay variable-only op and check incremental recompute =="
curl -fsS -X POST "$BASE/sessions/$SID/replay" -H 'Content-Type: application/json' \
  -d '{"ops":[{"type":"upsertVariable","path":"variables","data":{"id":"counter","type":"number","value":42}}]}' \
  | jq '{appliedOps, changed: .changedKeys, skipped: .skippedKeys, value: .project.variables[0].value}'
