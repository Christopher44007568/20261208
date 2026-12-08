#!/usr/bin/env bash
# End-to-end curl smoke for the download-link intent confirmer.
# Builds the server, starts it on a free port, exercises the full
# confirm / memory / cancel / conflict flow, then stops the server.
set -u

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -z "${SMOKE_PORT:-}" ]; then
  PORT="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')"
else
  PORT="$SMOKE_PORT"
fi
BASE="http://127.0.0.1:${PORT}"
BIN="$(mktemp -d)/dic-server"
SESSION="smoke-$$"
FAIL=0

log() { printf '\033[1;36m[smoke]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[FAIL]\033[0m %s\n' "$*"; FAIL=1; }

log "building server…"
(cd "$ROOT" && go build -o "$BIN" ./cmd/server) || { echo "build failed"; exit 2; }

"$BIN" -addr "127.0.0.1:${PORT}" -web "$ROOT/web" >/tmp/dic-smoke.log 2>&1 &
SERVER_PID=$!
trap 'kill "$SERVER_PID" 2>/dev/null || true' EXIT

for i in $(seq 1 40); do
  curl -sf "$BASE/api/health" >/dev/null 2>&1 && break
  sleep 0.25
done
curl -sf "$BASE/api/health" >/dev/null || { cat /tmp/dic-smoke.log; fail "server did not start"; exit 1; }

jget() { python3 -c 'import sys,json;d=json.load(sys.stdin);print(eval(sys.argv[1]))' "$1" < /dev/stdin; }

api() { curl -sS -H "X-Session-Id: $SESSION" -H "Content-Type: application/json" "$@"; }

log "1) prepare shows domain/type/size/chain"
PREP="$(api -d '{"linkId":"link-pack-zip"}' "$BASE/api/intents/prepare")"
echo "$PREP" | jget 'd["snapshot"]["domain"]' | grep -q cdn.files-example.com || fail "domain mismatch"
echo "$PREP" | jget 'd["snapshot"]["mime"]' | grep -q zip || fail "mime mismatch"
[ "$(echo "$PREP" | jget 'd["snapshot"]["sizeBytes"]')" = "2516582" ] || fail "size mismatch"
[ "$(echo "$PREP" | jget 'len(d["snapshot"]["sourceChain"])')" = "3" ] || fail "chain hops mismatch"
IID="$(echo "$PREP" | jget 'd["intent"]["id"]')"
REV="$(echo "$PREP" | jget 'd["revision"]')"
TURL="$(echo "$PREP" | jget 'd["temp"]["url"]')"
FP="$(echo "$PREP" | jget 'd["fingerprint"]')"

log "2) temporary address is live before confirm"
[ "$(curl -s -o /dev/null -w '%{http_code}' "$BASE$TURL")" = "200" ] || fail "temp URL not live"

log "3) confirm with remember creates one task"
CONF="$(api -d "{\"revision\":$REV,\"remember\":true,\"idempotencyKey\":\"smoke-1\"}" "$BASE/api/intents/$IID/confirm")"
TASK="$(echo "$CONF" | jget 'd["task"]["id"]')"
[ -n "$TASK" ] || fail "no task created"
[ "$(echo "$CONF" | jget 'd["grant"]["fingerprint"]')" = "$FP" ] || fail "grant not bound to fingerprint"

log "4) repeated clicks merge into the same task"
CONF2="$(api -d "{\"revision\":$REV,\"remember\":true,\"idempotencyKey\":\"smoke-2\"}" "$BASE/api/intents/$IID/confirm")"
[ "$(echo "$CONF2" | jget 'd["task"]["id"]')" = "$TASK" ] || fail "repeat created another task"
[ "$(api "$BASE/api/tasks" | jget 'len(d["tasks"])')" = "1" ] || fail "task list must contain exactly one"

log "5) download proxy streams the declared bytes"
CODE="$(curl -s -o /tmp/dic-smoke-download.bin -w '%{http_code}' -H "X-Session-Id: $SESSION" "$BASE/api/tasks/$TASK/download")"
[ "$CODE" = "200" ] || fail "download proxy status $CODE"
[ "$(stat -c%s /tmp/dic-smoke-download.bin)" = "2516582" ] || fail "downloaded size mismatch"

log "6) cancel on a fresh intent releases the temp address"
CANC="$(api -d '{"linkId":"link-manual-pdf"}' "$BASE/api/intents/prepare")"
CID="$(echo "$CANC" | jget 'd["intent"]["id"]')"
CURL="$(echo "$CANC" | jget 'd["temp"]["url"]')"
api -d '{"reason":"smoke cancel"}' "$BASE/api/intents/$CID/cancel" >/dev/null
[ "$(curl -s -o /dev/null -w '%{http_code}' "$BASE$CURL")" = "410" ] || fail "cancel did not release temp URL"

log "7) source change produces explicit conflict, never a silent pick"
SRC="$(api -d '{"linkId":"link-pack-zip"}' "$BASE/api/intents/prepare")"
SID2="$(echo "$SRC" | jget 'd["intent"]["id"]')"
SREV="$(echo "$SRC" | jget 'd["revision"]')"
api -d '{"mode":"source-changed","targetLinkId":"link-pack-zip"}' "$BASE/mockapi/scenario" >/dev/null
CODE="$(api -w '%{http_code}' -o /tmp/dic-smoke-conflict.json -d "{\"revision\":$SREV,\"idempotencyKey\":\"c1\"}" "$BASE/api/intents/$SID2/confirm")"
[ "$CODE" = "409" ] || fail "source-changed confirm should be 409, got $CODE"
grep -q SOURCE_CHANGED /tmp/dic-smoke-conflict.json || fail "conflict code missing"

log "8) mock API recorded confirmer request sources"
curl -s "$BASE/mockapi/requests" | grep -q 'confirmer:prepare' || fail "source log missing confirmer source"

if [ "$FAIL" -eq 0 ]; then
  log "ALL SMOKE CHECKS PASSED"
else
  cat /tmp/dic-smoke.log | tail -20
  exit 1
fi
