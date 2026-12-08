# 双语内容同步编辑器 (Bilingual Content Sync Editor)

在同一篇双语文档中并行维护中文（zh-CN）与英文（en-US）段落：任一语言的段落被修改后，
**只在另一语言对应的概念区间**上给出「需要复核」提示；段落拆分/合并通过**稳定概念 ID（CID）**
与谱系记录保持身份连续，绝不会因为下标重排而把整篇内容误判为变化。用户确认译文后提示清除，
源文再次变化会重新打开；未确认的译文始终可编辑。Go 标准库实现的 Mock API 记录每次双语同步的
**请求来源**，并对筛选后的变化批次执行可追踪的同步：成功与失败逐项留痕，第二次执行自动跳过
已完成的概念版本。

## 需求与实现对照

| 需求 | 实现位置 | 验证 |
| --- | --- | --- |
| 任一语言改段落，只提示另一语言对应区间 | `web/js/engine.js` `editBlock` → 仅置位对方语言 lane；`app.js` `fillReviewSlot` 渲染琥珀色复核条与区间元数据 | 11 个 Node 引擎用例 + 40 项 Playwright 检查 |
| 拆分保留稳定概念 ID | `splitBlockAt`：原 CID 保留在第一段，第二段铸造新 CID 并写 `splitFrom`，双语按比例+边界映射切分 | 引擎用例断言 CID 序列与文本划分；E2E 断言 `C-0007` 谱系标签 |
| 合并保留稳定概念 ID | `mergeAdjacent`：靠前段落 CID 作为 survivor，被并 CID 进入 `tombstones` 与 `mergedFrom` | 引擎用例断言 `C-0005` 退役、`mergedInto=C-0002`；E2E 断言合并后无 `C-0007` 卡片 |
| 不把整篇误判为变化 | 复核状态与同步差异均按 `CID + 内容哈希` 计算；未受影响 CID 的 lane 保持 `none` | 拆分/合并用例断言 `C-0004/C-0005/C-0006` 无标记 |
| 确认译文清除提示，源文再变重新打开 | `confirmReview` 置 `confirmed`；再次 `editBlock` 经 `markPending` 回到 `pending` 并累加 `reopenCount`，UI 显示「第 N 次打开」 | 引擎用例 + E2E reopen 断言 |
| 未确认译文仍可编辑 | 文本框始终可输入；编辑目标语言本身不会清除对方来源产生的提示，只会反向标记另一 lane | 引擎用例「unconfirmed translation stays editable」 |
| Go Mock API 记录请求来源、可重复验证 | `internal/server/server.go` 来源中间件 + `RequestLog`；`POST /api/reset` 清空全部轨迹并重置序号；前端每次请求带 `X-BSE-*` 头且同步体含完整 `source` | Go HTTP 测试断言来源与 runId；curl 脚本见下 |
| 筛选变化后继续同步，成功/失败各有可追踪记录 | 工具栏「待复核变化」筛选；`POST /api/sync` 生成 `run-N`，每个概念一条 `ItemRecord`（status/code/attempt/message/upstreamId），右侧面板按运行展开 | Go 引擎测试 + E2E run-1 混合结果断言 |
| 第二次执行避开已完成项 | 检查点以 `CID + sha256(内容+rev)` 为键；同版本再次提交返回 `skipped/ALREADY_COMPLETED`，不重复处理；失败项无检查点，可重试 | `TestMixedOutcomesAndSecondRunSkipsCompleted`；E2E run-2 断言 C1 skipped、C2 重试成功 |

## 运行

```bash
# 后端 + 内嵌前端（默认 :8080；本机 8080 被占用时可用 -addr 或 ADDR 换端口）
go run ./cmd/server -addr :18020
# 浏览器打开 http://127.0.0.1:18020/

# 也可用环境变量或外部 web 目录（前端改文件后无需重新编译）
ADDR=:18020 WEB_DIR=./web go run ./cmd/server
```

无任何第三方 Go 依赖（仅标准库）；前端为原生 HTML/CSS/ESM，无构建步骤。

## 测试

```bash
go test -count=1 ./...          # 引擎 skip/重试/故障规则 + HTTP 来源/重置/静态资源链路
npm test                         # node:test 引擎不变量（11 个用例）
node --check web/js/app.js       # 前端语法检查（package.json 已含 check:js）

# 可选：真实浏览器端到端场景（需要 playwright；仓库内脚本按 BASE 访问已启动的服务）
npm i -D playwright && npx playwright install chromium
BASE=http://127.0.0.1:18020 node web/smoke/e2e.mjs
# 本机已有 Playwright 时也可指定浏览器：
E2E_CHROMIUM=/path/to/chrome BASE=http://127.0.0.1:18020 node web/smoke/e2e.mjs
```

`web/smoke/e2e.mjs` 驱动完整业务路径（启动时经 `POST /api/reset` 保证可重复→编辑→区间标记→
筛选→混合同步→二次跳过→确认/重开→拆分→合并→来源日志→刷新持久化），共 39 项断言，
已在 Chromium 1255 + Go 1.27 下全部通过；UI「重置演示数据」按钮另有独立手测验证。

## 目录结构

```
cmd/server/main.go            入口：-addr/-web 标志或 ADDR/WEB_DIR 环境变量
internal/model/model.go       Source/Concept/SyncRequest/Run/ItemRecord/RequestLog/Checkpoint
internal/seed/seed.go         固定 6 个双语概念种子文档（与前端内置种子一致）
internal/store/store.go       互斥锁内存存储：请求日志、运行、逐项台账、检查点、序号
internal/sync/engine.go       同步执行：CID+哈希检查点跳过、确定性 Mock 成败规则
internal/server/server.go     路由、来源记录中间件、JSON 错误、CORS、静态/内嵌资源
internal/sync/engine_test.go  混合成败、二次跳过、fail-once 重试、内容版本变化、重置
internal/server/server_test.go HTTP 全链路：文档/静态资源/来源/运行/跳过/重置/400/404
web/index.html                编辑器骨架（工具栏、段落列表、记录侧栏、toast）
web/styles.css                样式：复核高亮、卡片、运行/请求/检查点面板、响应式
web/js/engine.js              纯函数领域引擎：CID、复核状态机、拆分/合并、筛选、载荷
web/js/api.js                 Fetch 客户端：持久化 clientId、会话、X-BSE-* 来源头
web/js/app.js                 控制器：渲染、事件委托、同步流程、记录面板、localStorage
web/js/engine.test.mjs        Node 内置 test runner 的引擎不变量测试
web/smoke/e2e.mjs             Playwright 完整业务场景（40 项断言）
web/embed.go                  //go:embed 前端资源，单二进制即可分发
```

## 领域模型与复核状态机

- **稳定概念 ID（CID）**：种子为 `C-0001…C-0006`。文本编辑只改 `zh/en/rev`，永不换 ID；
  拆分时原 ID 留在第一段、新段铸造 `C-000n` 并带 `splitFrom`；合并时靠前 ID 作为 survivor，
  被并 ID 写入 `tombstones` 与 survivor 的 `mergedFrom`。所有结构操作同时进入 `structuralOps`
  并随同步运行上报，形成可回溯谱系。
- **两条复核 lane**：`review[cid].en` 表示「英文需要复核（中文源变化）」，`review[cid].zh`
  对称。状态为 `none → pending → confirmed`；`confirmed` 后对应源语言再次编辑会回到
  `pending` 且 `reopenCount+1`。确认只清提示、不改文本、不锁编辑；同步成功也**不**清除
  复核提示——只有用户显式确认才清除。
- **复核区间**：每条 finding 带 `cid/lane/reason(edit|split|merge)/start/end/targetLength`，
  UI 在目标语言列渲染复核条（区间 `CID/LANG · 字符 0–N`）与「确认译文」按钮，并给目标
  文本框琥珀色高亮；无关卡片零标记。
- **同步选择集**：筛选器 `all | changed | failed`。`changed` = 存在 pending lane 的概念；
  `failed` = 最近一次同步逐项记录为 failed 的概念。同步按钮只提交当前筛选集。

## HTTP API

所有 `/api/*` 响应为 JSON；错误体形如 `{"ok":false,"error":{"code":"...","message":"..."}}`。
每个请求（含静态资源）都会进入请求访问日志，`/api/sync` 的日志条目额外带解析后的
`source`（请求体优先，`X-BSE-*` 头兜底）与 `runId`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查 |
| GET | `/api/document` | 固定种子双语文档（6 个 CID 概念） |
| POST | `/api/sync` | 执行一次双语同步；返回 `{ok, run}`，run 含逐项记录与计数 |
| GET | `/api/runs` | 全部同步运行（按执行顺序，含每 item 状态/代码/尝试次数/上游 ID） |
| GET | `/api/requests` | 请求来源访问日志（seq 递增，含 method/path/status/source/runId） |
| GET | `/api/checkpoints` | 已完成概念检查点（CID、内容哈希、run、upstreamId） |
| GET | `/api/state` | 上述四类状态的聚合快照 |
| POST | `/api/reset` | 清空 requests/runs/itemRecords/checkpoints 并重置序号，返回种子文档 |
| GET | `/`、`/js/*`、`/styles.css` | 内嵌或 `-web` 指定的前端静态资源 |

`POST /api/sync` 请求体要点：

```json
{
  "source": {"app":"curl-verify","clientId":"curl-client-001","sessionId":"s1",
             "user":"verifier","entry":"curl","trigger":"sync-changed"},
  "mode": "filtered-changes",
  "filter": "changed",
  "chaos": {"enabled": true, "failCids": ["C-0002"], "failOnce": true,
            "code": "MOCK_TRANSLATE_TIMEOUT"},
  "lineageOps": [{"type":"split","cid":"C-0002","into":["C-0002","C-0007"],"at":1796687000000}],
  "items": [
    {"cid":"C-0001","zh":"中文段落（已修改）","en":"English paragraph","rev":2},
    {"cid":"C-0002","zh":"稳定概念编号","en":"Stable concept id","rev":1}
  ]
}
```

Mock 成败规则全部确定、可重复：

1. 该 `CID + 内容哈希` 已有成功检查点 → `skipped / ALREADY_COMPLETED`，不再处理（第二次执行避完成项）；
2. `item.mockFail=true` → 每次都失败 `MOCK_ITEM_FAILURE`；
3. 文本含 `[[MOCK_FAIL]]` → 失败 `MOCK_CONTENT_REJECTED`；
4. `chaos.failCids` 命中且 `failOnce=true` → 同一内容版本的**第一次**尝试失败
   `MOCK_TRANSLATE_TIMEOUT`，重试即成功（前端「故障注入」开关默认勾选，固定让本批最后一个
   概念首试失败，从而一次操作即可看到成功与失败两类记录）；
5. 其余 → 成功并写入检查点，分配确定性上游号 `UP-<runSeq>-<CID>`。

## 可重复验证（curl 脚本）

```bash
go run ./cmd/server -addr :18020 &
BASE=http://127.0.0.1:18020
curl -s -X POST $BASE/api/reset >/dev/null
# 1) 首次同步：C-0001 成功、C-0002 故障注入失败（同一请求体可反复重放）
curl -s -X POST $BASE/api/sync -H 'Content-Type: application/json' --data @sync-body.json
# 2) 第二次相同请求：C-0001 skipped(ALREADY_COMPLETED)，C-0002 重试成功
curl -s -X POST $BASE/api/sync -H 'Content-Type: application/json' --data @sync-body.json
# 3) 第三次：两项全部 skipped
curl -s $BASE/api/runs | python3 -m json.tool
curl -s $BASE/api/requests | python3 -m json.tool   # 每条 /api/sync 都带 source 与 runId
curl -s $BASE/api/checkpoints | python3 -m json.tool
curl -s -X POST $BASE/api/reset                      # 回到干净状态，可无限重复
```

浏览器内的手动验收路径与 `web/smoke/e2e.mjs` 一致：修改 C-0001/C-0002 中文 → 仅对应英文列出现
复核条 → 「待复核变化」筛选 → 同步（记录面板出现 run-1：1 成功 1 失败）→ 再点同步
（run-2：C-0001 跳过、C-0002 成功）→ 确认 C-0001 译文提示消失 → 再改 C-0001 中文提示重开 →
在 C-0003 光标处拆分（出现 `C-0007` 与谱系标签，仅 C-0003/C-0007 被标记）→ 合并 C-0003 与
C-0007（`C-0003` 保留、`C-0007` 进入谱系，仅 C-0003 双 lane 标记）→ 刷新页面状态保持。
