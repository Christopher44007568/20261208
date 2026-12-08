#!/usr/bin/env bash
# 结构化引用图更新器 —— 对运行中的服务做端到端接口冒烟。
# 用法：
#   go run ./cmd/server -addr 127.0.0.1:18026   # 另一个终端
#   bash scripts/smoke.sh                          # 默认 BASE=http://127.0.0.1:18026/api
#   BASE=http://localhost:8080/api bash scripts/smoke.sh
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:18026/api}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

PASS=0
FAIL=0
check() { # name  expected-jq-expression  actual-json-file
  local name="$1" expr="$2" file="$3"
  if jq -e "$expr" "$file" >/dev/null 2>&1; then
    echo "PASS $name"; PASS=$((PASS+1))
  else
    echo "FAIL $name (expr: $expr)"; jq . "$file" 2>/dev/null || true; FAIL=$((FAIL+1))
  fi
}
post() { # path  json-body  out-file
  curl -fsS -X POST "$BASE$1" -H 'Content-Type: application/json' -d "$2" -o "$3"
}

echo "== 1. 初始快照：有效 4 / 循环 4 / 悬空 1 =="
curl -fsS "$BASE/state" -o "$TMP/state0.json"
check "seed version v1" '.version == 1' "$TMP/state0.json"
check "health 4/4/1" '.health.validCount == 4 and .health.circularCount == 4 and .health.danglingCount == 1' "$TMP/state0.json"
check "R-1007 dangling ATT-900 with reason" \
  '[.references[] | select(.id=="R-1007") | {s:.status, b:.targetBizNo, r:(.reason|contains("ATT-900"))}] | .[0].s=="dangling" and .[0].b=="ATT-900" and .[0].r==true' \
  "$TMP/state0.json"

echo "== 2. 重命名 CH-002：只改写有效 R-1001，循环 R-1004 隔离 =="
post /rename '{"bizNo":"CH-002","newName":"登录与身份验证"}' "$TMP/rename.json"
check "rename result updates R-1001 old->new" \
  '.result.updated[0].referenceId=="R-1001" and .result.updated[0].oldText=="登录与认证" and .result.updated[0].newText=="登录与身份验证"' \
  "$TMP/rename.json"
check "rename isolates circular R-1004" \
  '.result.circular[0].id=="R-1004" and .result.circular[0].status=="circular"' "$TMP/rename.json"
check "state R-1001 rewritten" \
  '[.state.references[] | select(.id=="R-1001") | .text][0]=="登录与身份验证"' "$TMP/rename.json"
check "state R-1004 keeps old text" \
  '[.state.references[] | select(.id=="R-1004") | .text][0]=="登录与认证"' "$TMP/rename.json"
check "version bumped to 2 and undo available" '.state.version==2 and .state.canUndo==true' "$TMP/rename.json"

echo "== 3. 撤销重命名：恢复原目标与引用文本 =="
post /undo '{}' "$TMP/undo.json"
check "undo restores CH-002 name" \
  '[.state.nodes[] | select(.bizNo=="CH-002") | .name][0]=="登录与认证"' "$TMP/undo.json"
check "undo restores R-1001 text" \
  '[.state.references[] | select(.id=="R-1001") | .text][0]=="登录与认证"' "$TMP/undo.json"

echo "== 4. 删除 ATT-001 前列出全部依赖 =="
curl -fsS "$BASE/dependencies?bizNo=ATT-001" -o "$TMP/deps.json"
check "ATT-001 has exactly 1 dependency R-1006 from 数据导出" \
  '.count==1 and .dependencies[0].reference.id=="R-1006" and .dependencies[0].sourceName=="数据导出"' "$TMP/deps.json"

echo "== 5. 确认删除：R-1006 隔离为悬空，悬空数 2 =="
post /delete '{"bizNo":"ATT-001"}' "$TMP/delete.json"
check "delete reports R-1006 dangling and R-1008 outgoing removed" \
  '(.result.danglingReferenceIds|index("R-1006")) != null and (.result.removedReferenceIds|index("R-1008")) != null' \
  "$TMP/delete.json"
check "post-delete health dangling 2 / valid 2 / circular 4" \
  '.state.health.danglingCount==2 and .state.health.validCount==2 and .state.health.circularCount==4' "$TMP/delete.json"
check "R-1006 now dangling pointing ATT-001" \
  '[.state.references[] | select(.id=="R-1006") | .status][0]=="dangling"' "$TMP/delete.json"

echo "== 6. 撤销删除恢复 =="
post /undo '{}' "$TMP/undo-del.json"
check "undo delete restores 7 nodes / 9 refs / dangling 1" \
  '(.state.nodes|length)==7 and (.state.references|length)==9 and .state.health.danglingCount==1' "$TMP/undo-del.json"

echo "== 7. 新增引用 CH-003 -> TERM-001：默认文本=目标名，方向自动 =="
post /references '{"sourceBizNo":"CH-003","targetBizNo":"TERM-001"}' "$TMP/add.json"
check "new ref R-1010 valid with target name text" \
  '.result.reference.id=="R-1010" and .result.reference.text=="访问令牌" and .result.reference.status=="valid"' "$TMP/add.json"
check "direction label contains kinds and arrow" \
  '(.result.direction.label|contains("章节")) and (.result.direction.label|contains("术语")) and .result.direction.arrow=="→"' "$TMP/add.json"
check "valid count now 5" '.state.health.validCount==5' "$TMP/add.json"

echo "== 8. 失败步骤：空名称重命名返回 400 与原因，版本不变 =="
VERSION_BEFORE="$(jq -r '.state.version' "$TMP/add.json")"
curl -sS -o "$TMP/bad-rename.json" -w '%{http_code}' -X POST "$BASE/rename" \
  -H 'Content-Type: application/json' -d '{"bizNo":"CH-002","newName":""}' > "$TMP/code1"
CODE1="$(cat "$TMP/code1")"
if [ "$CODE1" = "400" ] && jq -e '.error | contains("不能为空")' "$TMP/bad-rename.json" >/dev/null; then
  echo "PASS empty rename 400 + reason"; PASS=$((PASS+1))
else
  echo "FAIL empty rename code=$CODE1 body=$(cat "$TMP/bad-rename.json")"; FAIL=$((FAIL+1))
fi
curl -fsS "$BASE/state" -o "$TMP/state-after-fail.json"
check "failed rename does not bump version (was v$VERSION_BEFORE)" \
  ".version == $VERSION_BEFORE" "$TMP/state-after-fail.json"

echo "== 9. 未知业务编号给出原因（404） =="
CODE2="$(curl -sS -o "$TMP/bad-biz.json" -w '%{http_code}' -X POST "$BASE/rename" \
  -H 'Content-Type: application/json' -d '{"bizNo":"CH-999","newName":"X"}')"
if [ "$CODE2" = "404" ] && jq -e '.code=="not_found" and (.error|contains("CH-999"))' "$TMP/bad-biz.json" >/dev/null; then
  echo "PASS unknown biz 404 + reason"; PASS=$((PASS+1))
else
  echo "FAIL unknown biz code=$CODE2 body=$(cat "$TMP/bad-biz.json")"; FAIL=$((FAIL+1))
fi

echo "== 10. 重置示例数据 =="
post /reset '{}' "$TMP/reset.json"
check "reset back to v1 4/4/1 and no undo" \
  '.state.version==1 and .state.canUndo==false and .state.health.validCount==4 and .state.health.circularCount==4 and .state.health.danglingCount==1' \
  "$TMP/reset.json"

echo
echo "SMOKE RESULT: PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
