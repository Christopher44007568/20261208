#!/usr/bin/env bash
# End-to-end smoke for the facet result explorer Go proxy.
# Builds the binary, starts it on a free loopback port, and asserts the
# renderable payload contract plus structured exception reasons with curl.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PORT="${FACET_SMOKE_PORT:-}"
if [[ -z "$PORT" ]]; then
  PORT="$(node -e 'const net=require("net");const s=net.createServer();s.listen(0,()=>{const p=s.address().port;s.close(()=>console.log(p));})')"
fi
BASE="http://127.0.0.1:${PORT}"
BIN="$(mktemp -d)/facetproxy"
LOG="$(mktemp)"

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$LOG"
}
trap cleanup EXIT

echo "==> go build"
go build -o "$BIN" ./cmd/facetproxy

echo "==> start proxy on $BASE"
"$BIN" -addr "127.0.0.1:${PORT}" -web "$ROOT/web" >"$LOG" 2>&1 &
SERVER_PID=$!

for i in $(seq 1 40); do
  if curl -fsS "$BASE/healthz" >/dev/null 2>&1; then break; fi
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    echo "server exited early:" >&2; cat "$LOG" >&2; exit 1
  fi
  sleep 0.25
done

check() {
  local name="$1" file="$2" pattern="$3"
  if ! grep -Fq "$pattern" "$file"; then
    echo "FAIL: $name — missing pattern: $pattern" >&2
    echo "--- response ---" >&2; cat "$file" >&2
    exit 1
  fi
  echo "ok: $name"
}

TMP="$(mktemp -d)"

echo "==> healthz"
curl -fsS "$BASE/healthz" -o "$TMP/health.json"
check health-local-only "$TMP/health.json" '"localOnly":true'

echo "==> default renderable payload (same snapshot, stable order, skipped audit)"
curl -fsS "$BASE/api/explore" -o "$TMP/default.json"
check default-count "$TMP/default.json" '"resultCount":26'
check default-order-first "$TMP/default.json" '"resultOrder":["ds-001"'
check default-order-last "$TMP/default.json" 'ds-026"]'
check default-digest "$TMP/default.json" '"digest":"'
check default-skip-audit "$TMP/default.json" '"kind":"payload_skipped"'
check default-skip-source "$TMP/default.json" 'grid-meter/v1'
check default-request-id "$TMP/default.json" '"requestId":"'

echo "==> include weather: counts + blocker reason/source"
curl -fsS "$BASE/api/explore?c=domain.weather.include" -o "$TMP/weather.json"
check weather-count "$TMP/weather.json" '"resultCount":7'
check weather-own-count "$TMP/weather.json" '"value":"weather","label":"气象监测","count":7'
check overseas-blocker "$TMP/weather.json" '恢复 2 条候选记录'
check overseas-blocker-source "$TMP/weather.json" 'weather-obs/v3'
check weather-chip "$TMP/weather.json" '"mode":"include"'

echo "==> exclude csv: monthly becomes unavailable with exclude blocker"
curl -fsS "$BASE/api/explore?c=format.csv.exclude" -o "$TMP/exclude.json"
check exclude-count "$TMP/exclude.json" '"resultCount":16'
check monthly-blocker "$TMP/exclude.json" '排除 数据格式「CSV 表格」'

echo "==> combination weather + xlsx: empty result, chips stay removable"
curl -fsS "$BASE/api/explore?c=domain.weather.include&c=format.xlsx.include" -o "$TMP/combo.json"
check combo-empty "$TMP/combo.json" '"resultCount":0'
check combo-two-chips "$TMP/combo.json" '"activeChips":[{"facetKey":"domain"'
check combo-joint "$TMP/combo.json" '"joint":true'

echo "==> selected skipped value still returns removable chip + audit"
curl -fsS "$BASE/api/explore?c=domain.energy.include" -o "$TMP/skipped.json"
check skipped-result "$TMP/skipped.json" '"resultCount":0'
check skipped-chip-flag "$TMP/skipped.json" '"skipped":true'
check skipped-audit-selected "$TMP/skipped.json" '"kind":"payload_skipped","facetKey":"domain","facetLabel":"数据领域","value":"energy","valueLabel":"能源电力","selected":true'

echo "==> POST JSON conditions"
curl -fsS -X POST "$BASE/api/explore" -H 'Content-Type: application/json' \
  -d '{"conditions":[{"facetKey":"domain","value":"transport","mode":"include"},{"facetKey":"freq","value":"realtime","mode":"include"}]}' \
  -o "$TMP/post.json"
check post-d2-count "$TMP/post.json" '"resultCount":2'
check post-d2-order "$TMP/post.json" '"resultOrder":["ds-010","ds-011"]'

echo "==> structured exception reasons"
curl -s -o "$TMP/bad-facet.json" -w '%{http_code}' "$BASE/api/explore?c=nope.x.include" >"$TMP/bad-facet.code"
[[ "$(cat "$TMP/bad-facet.code")" == "400" ]] || { echo "bad facet status $(cat "$TMP/bad-facet.code")" >&2; exit 1; }
check bad-facet-code "$TMP/bad-facet.json" '"code":"unknown_facet"'
check bad-facet-reason "$TMP/bad-facet.json" '未知分面'

curl -s -o "$TMP/fault-up.json" -w '%{http_code}' "$BASE/api/explore?fault=upstream" >"$TMP/fault-up.code"
[[ "$(cat "$TMP/fault-up.code")" == "502" ]] || { echo "fault status $(cat "$TMP/fault-up.code")" >&2; exit 1; }
check fault-code "$TMP/fault-up.json" '"code":"mock_upstream_failure"'
check fault-reason "$TMP/fault-up.json" '请求代理向分面上游拉取模拟快照时失败'
check fault-source "$TMP/fault-up.json" 'mock-upstream:facet-feed'

curl -s -o "$TMP/fault-timeout.json" -w '%{http_code}' "$BASE/api/explore?fault=timeout" >"$TMP/fault-timeout.code"
[[ "$(cat "$TMP/fault-timeout.code")" == "504" ]] || { echo "timeout status" >&2; exit 1; }
check timeout-code "$TMP/fault-timeout.json" '"code":"mock_upstream_timeout"'

echo "==> static explorer assets"
curl -fsS "$BASE/" -o "$TMP/index.html"
check index-title "$TMP/index.html" '分面结果探索器'
curl -fsS "$BASE/js/app.js" -o "$TMP/app.js"
check app-module "$TMP/app.js" 'fetchExplore'
curl -fsS "$BASE/styles.css" -o "$TMP/styles.css"
check styles "$TMP/styles.css" '.opt-reason'

rm -rf "$TMP"
echo ""
echo "SMOKE OK — facet proxy at $BASE passed all checks"
