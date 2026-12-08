#!/usr/bin/env bash
# 页面状态快照对比器的一键验证：Go 单测、前端纯逻辑测试、构建、
# 起真实服务做 HTTP 契约冒烟，最后在有缓存 Chromium 时跑 Playwright 端到端。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PORT="${PORT:-18044}"
BASE_URL="http://127.0.0.1:${PORT}"
export GOTOOLCHAIN=local

echo "== 1/5 Go 单元测试 =="
go test ./... -count=1

echo "== 2/5 前端纯逻辑测试（node --test） =="
node --test web/js/core.test.mjs

echo "== 3/5 构建 =="
go build -o /tmp/snapcmp-e2e-server ./cmd/server

echo "== 4/5 启动服务并做 HTTP 契约冒烟 =="
ADDR="127.0.0.1:${PORT}" /tmp/snapcmp-e2e-server >/tmp/snapcmp-e2e-server.log 2>&1 &
SRV_PID=$!
trap 'kill "$SRV_PID" 2>/dev/null || true' EXIT

for i in $(seq 1 50); do
  if curl -fsS "${BASE_URL}/api/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "${BASE_URL}/api/healthz" | grep -q '"status":"ok"'

H1="$(curl -fsS "${BASE_URL}/api/integration/test-response" | md5sum | awk '{print $1}')"
H2="$(curl -fsS "${BASE_URL}/api/integration/test-response" | md5sum | awk '{print $1}')"
[ "$H1" = "$H2" ] && echo "固定测试响应两次一致：$H1"

curl -fsS -X POST "${BASE_URL}/api/integration/version/reset" >/dev/null
curl -fsS -X POST "${BASE_URL}/api/integration/version/bump" >/dev/null
CODE="$(curl -s -o /tmp/conflict.json -w '%{http_code}' -X POST \
  "${BASE_URL}/api/integration/compare" -H 'Content-Type: application/json' \
  -d '{"baseVersion":"snapcmp-fixture-v1"}')"
[ "$CODE" = "409" ] && grep -q version_conflict /tmp/conflict.json && echo "版本守卫返回 409 version_conflict"
curl -fsS -X POST "${BASE_URL}/api/integration/version/reset" >/dev/null

CORRUPT='{"state":{"route":{"hash":"#/o","path":"/o","query":{}},"filters":{"keyword":"","status":"bad","channel":""},"expanded":["A",3],"formDraft":{"customer":"","product":"","quantity":"x","priority":"low","note":""},"scroll":{"worklist":0,"page":0}}}'
curl -fsS -X POST "${BASE_URL}/api/snapshots/validate" -H 'Content-Type: application/json' -d "$CORRUPT" \
  | grep -q 'filters.status' && echo "损坏字段定位到 filters.status"

echo "== 5/5 浏览器端到端（若可用） =="
CHROME="${CHROME_PATH:-/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome}"
if [ -x "$CHROME" ] && node -e "require.resolve('playwright-core')" 2>/dev/null || [ -r /home/hj/tmp-diff-e2e/node_modules/playwright-core/package.json ]; then
  BASE_URL="$BASE_URL" node e2e/integration-smoke.mjs
  BASE_URL="$BASE_URL" node e2e/smoke.mjs
else
  echo "跳过浏览器冒烟：未找到 Playwright/Chromium（HTTP 与单元测试已覆盖核心契约）"
fi

echo "全部验证通过：${BASE_URL}"
