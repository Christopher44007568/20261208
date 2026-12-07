#!/usr/bin/env bash
# End-to-end smoke test for the snapshot comparator:
# starts the real server, exercises the HTTP API including response version
# stamps, reorder classification, baseline switching and corrupt-snapshot
# handling, then tears everything down.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATA_DIR="$(mktemp -d)"

pick_port() {
  python3 - <<'PY'
import socket
s = socket.socket()
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
}

ADDR="127.0.0.1:$(pick_port)"

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$DATA_DIR"
}
trap cleanup EXIT

cd "$ROOT"
go build -o "$DATA_DIR/snapshot-server" ./cmd/snapshot-server
"$DATA_DIR/snapshot-server" -addr "$ADDR" -data "$DATA_DIR/data" >"$DATA_DIR/server.log" 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 50); do
  if curl -sf "http://$ADDR/api/snapshots" >/dev/null 2>&1; then
    break
  fi
  sleep 0.1
done

fail() {
  echo "E2E FAIL: $*" >&2
  cat "$DATA_DIR/server.log" >&2
  exit 1
}

echo "1. create base snapshot and check version headers"
BASE_HEADERS=$(curl -sD - -o "$DATA_DIR/base.json" \
  -H 'Content-Type: application/json' \
  -d '{"name":"base","entities":[{"id":"a","fields":{"v":1}},{"id":"b","fields":{"v":2}}]}' \
  "http://$ADDR/api/snapshots")
grep -qi '^X-Snapshot-Version: .' <<<"$BASE_HEADERS" || fail "missing X-Snapshot-Version"
grep -qi '^X-Response-Version: .' <<<"$BASE_HEADERS" || fail "missing X-Response-Version"

echo "2. create reordered head snapshot"
curl -sf -H 'Content-Type: application/json' \
  -d '{"name":"head","entities":[{"id":"b","fields":{"v":2}},{"id":"a","fields":{"v":1}}]}' \
  "http://$ADDR/api/snapshots" >/dev/null

echo "3. diff must classify reorder as moved, not add+delete"
DIFF=$(curl -sf "http://$ADDR/api/diff?base=base&head=head")
grep -q '"added":0' <<<"$DIFF" || fail "reorder reported adds: $DIFF"
grep -q '"deleted":0' <<<"$DIFF" || fail "reorder reported deletes: $DIFF"
grep -q '"moved":2' <<<"$DIFF" || fail "reorder not counted as moved: $DIFF"
grep -q '"changed":0' <<<"$DIFF" || fail "unchanged rows reported changed: $DIFF"

echo "4. working-data diff detects a field value change"
WORKING_DIFF=$(curl -sf -H 'Content-Type: application/json' \
  -d '{"base":"base","entities":[{"id":"a","fields":{"v":1}},{"id":"b","fields":{"v":99}}]}' \
  "http://$ADDR/api/diff")
grep -q '"changed":1' <<<"$WORKING_DIFF" || fail "value change not detected: $WORKING_DIFF"
grep -q '"moved":0' <<<"$WORKING_DIFF" || fail "stable rows reported moved: $WORKING_DIFF"

echo "5. corrupt snapshot is explicit, not silently recovered"
printf '{broken-json' >"$DATA_DIR/data/broken.snapshot.json"
CORRUPT_CODE=$(curl -s -o "$DATA_DIR/corrupt.json" -w '%{http_code}' \
  "http://$ADDR/api/snapshots/broken")
[[ "$CORRUPT_CODE" == "422" ]] || fail "corrupt snapshot status $CORRUPT_CODE"
grep -q '"corrupt":true' "$DATA_DIR/corrupt.json" || fail "corrupt flag missing"
curl -sf -X DELETE "http://$ADDR/api/snapshots/broken" >/dev/null

echo "6. missing snapshot returns 404"
MISSING_CODE=$(curl -s -o /dev/null -w '%{http_code}' \
  "http://$ADDR/api/snapshots/does-not-exist")
[[ "$MISSING_CODE" == "404" ]] || fail "missing snapshot status $MISSING_CODE"

echo "7. static frontend is served and stamped"
INDEX_HEADERS=$(curl -sD - -o /dev/null "http://$ADDR/")
grep -qi '^X-Response-Version: .' <<<"$INDEX_HEADERS" || fail "static response not stamped"

echo "E2E OK"
