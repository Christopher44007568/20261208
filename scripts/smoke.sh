#!/usr/bin/env bash
# API smoke test for the CSP violation replayer.
# Builds the server, starts it on an ephemeral port with a temp data dir,
# and verifies the core guarantees over HTTP. Requires curl and python3.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

WORK="$(mktemp -d)"
SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then kill "$SERVER_PID" 2>/dev/null || true; wait "$SERVER_PID" 2>/dev/null || true; fi
}
trap cleanup EXIT

PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BIN="$WORK/cspreplay"
echo "== build =="
go build -o "$BIN" .

echo "== start server on 127.0.0.1:$PORT =="
"$BIN" -addr "127.0.0.1:$PORT" -data "$WORK/store.json" >"$WORK/server.log" 2>&1 &
SERVER_PID=$!
BASE="http://127.0.0.1:$PORT"

for _ in $(seq 1 60); do
  if curl -sf "$BASE/api/health" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -sf "$BASE/api/health" >/dev/null

echo "== test endpoint version marker + headers =="
curl -sf -D "$WORK/ver.headers" -o "$WORK/ver.json" "$BASE/api/test/version"
grep -qi '^X-CSP-Test-Version: test-endpoint-v3' "$WORK/ver.headers"
grep -q '"version": "test-endpoint-v3"' "$WORK/ver.json"
curl -sf "$BASE/test/version/compare?a=test-endpoint-v1&b=test-endpoint-v3" | grep -q '"relation": "older"'

echo "== local-only probe guard =="
if curl -s -o /dev/null -w '%{http_code}' "$BASE/api/test/probe?resource=https://evil.example.com/x.js" | grep -q '^403$'; then
  echo "  external probe rejected (403)"
else
  echo "  ERROR: external probe was not rejected"; exit 1
fi
curl -sf "$BASE/api/test/probe?resource=fixture/app.js" | grep -q '"localOnly": true'

echo "== core replay / incremental / history checks =="
BASE="$BASE" WORK="$WORK" python3 - <<'PY'
import json, os, urllib.request, urllib.error

BASE = os.environ["BASE"]

def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data,
                                 headers={"Content-Type": "application/json"}, method=method)
    try:
        with urllib.request.urlopen(req) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read())

code, state = call("GET", "/api/state")
assert code == 200
events = state["data"]["events"]
assert len(events) == 16, len(events)
assert len(state["groups"]["page"]) == 8
assert len(state["groups"]["resource"]) == 14
assert len(state["groups"]["directive"]) == 7
base_run = state["data"]["runs"][0]
assert base_run["policyId"] == "policy-v1" and len(base_run["results"]) == 16

code, bad = call("POST", "/api/policy", {"text": "garbage directive !!"})
assert code == 400, (code, bad)

v1 = state["data"]["policies"][0]["text"]
v2 = v1.replace(
    "script-src 'self' https://cdn.example.net https://js.example.com",
    "script-src 'self' https://cdn.example.net https://js.example.com "
    "https://tracker.example.org https://widgets.blog-cdn.example.net")
code, upd = call("POST", "/api/policy", {"text": v2, "note": "smoke v2"})
assert code == 200, upd
assert upd["update"]["version"]["id"] == "policy-v2"
assert [c["directive"] for c in upd["update"]["changes"]] == ["script-src"]
assert upd["affectedCount"] == 4, upd["affectedCount"]

code, run = call("POST", "/api/replay", upd["replayRequest"])
assert code == 200 and run["status"] == "completed" and len(run["results"]) == 4
by_uri = {}
for v in run["results"]:
    ev = next(e for e in events if e["id"] == v["eventId"])
    by_uri[ev["blockedUri"]] = v
assert by_uri["https://tracker.example.org/analytics.js"]["decision"] == "allowed"
assert by_uri["https://widgets.blog-cdn.example.net/comment-widget.js"]["decision"] == "allowed"
assert by_uri["https://legacy-cdn.example.com/lib/jquery-3.6.min.js"]["decision"] == "blocked"
assert by_uri["inline"]["decision"] == "blocked"

code, base_after = call("GET", f"/api/runs/{base_run['id']}")
assert base_after["policyId"] == "policy-v1" and len(base_after["results"]) == 16
code, runs = call("GET", "/api/runs")
assert len(runs["runs"]) == 2

tracker = next(e for e in events if "tracker.example.org" in e["blockedUri"])
code, detail = call("GET", f"/api/events/{tracker['id']}")
tl = [(t["policyId"], t["verdict"]["decision"]) for t in detail["timeline"]]
assert tl == [("policy-v1", "blocked"), ("policy-v2", "allowed")], tl

code, imp = call("POST", "/api/import", {"sample": True})
assert code == 200 and imp["addedCount"] == 0 and imp["skippedCount"] == 16
print("  core checks passed: grouping, incremental scope, verdicts, history, dedupe")
PY

echo "SMOKE OK"
