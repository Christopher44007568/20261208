# 本地存储能力实验台（Storage Capability Bench）

一个零依赖前端实验台 + Go 标准库模拟接口，用来演练 **IndexedDB / localStorage / 内存回退**
三种本地存储的切换与降级，并由 Go 模拟接口制造**超时、重发、容量不足、隐私模式禁用**等故障，
把“客户端以为的状态”和“服务端/存储里的真实状态”并排对照，定位超时重发差异。

## 它解决什么问题

- 容量不足（`QuotaExceededError`）或隐私模式禁用存储时，写入会失败，但**当前草稿必须仍可导出**，
  任何界面提示都不能把失败伪装成持久化成功。
- 存储能力变化时，第一优先级是**保住当前草稿**：草稿工作副本独立于存储引擎，切换引擎不清空内容；
  用户可以先导出，再切换到内存等回退存储。
- 刷新前必须明确列出**哪些内容只存在内存 / 尚未确认**；`beforeunload` 与“模拟刷新”给出清单。
- 隐私模式下失败只记为 `failed`，绝不写成持久成功；存储恢复后，**只迁移已确认（durable）的内容**。
- 降级实验中某一步失败后，**成功项与失败项分别保留**；“重试失败项”只调度失败项，
  成功项不会重复执行；每次调度使用稳定幂等键，Go 侧同一逻辑写入最多落库一次。

## 目录结构

```
go.mod                         模块 storagebench（仅 Go 标准库）
cmd/server/main.go             HTTP 服务入口（-addr :8080 -web ./web）
internal/sim/
  sim.go                       模拟器核心：故障规则、幂等索引、请求日志、状态快照
  write.go                     写入/超时延迟/重发去重/配额与隐私拒绝
  sim_test.go                  核心行为测试（含 -race 可跑）
internal/api/
  handler.go                   路由、JSON 信封、CORS、静态托管
  handler_test.go              httptest 测试：断连后落库、重发去重、故障、静态资源
web/
  index.html                   实验台页面（两个 Tab：草稿存储台 / 降级实验）
  styles.css                   仪器风格样式（响应式）
  favicon.svg
  js/
    storage/adapters.js        MemoryKV / LocalStorageKV / IndexedDBKV + 故障闸门 + StorageRig
    draft-store.js             草稿状态机：unconfirmed/durable/volatile/failed、导出、刷新计划、确认迁移
    experiment/client.js       Go 客户端：AbortController 超时、同幂等键重发、错误分类
    experiment/runner.js        实验步骤编排：成功/失败分列、仅重试失败项、执行计数
    experiment/diff.js         客户端视图 × 服务端真相的差异判定
    app.js                     DOM 装配与交互
  test/                        Node 内置测试运行器（29 个用例，零依赖）
    adapters.test.js
    draft-store.test.js
    client.test.js
    runner.test.js
    diff.test.js
package.json                   npm test / npm run serve
Makefile                       make test / make run
```

## 运行

```bash
# 1) 启动 Go 模拟接口并托管实验台（默认 :8080；端口被占用时换端口）
go run ./cmd/server -addr 127.0.0.1:8080 -web ./web
# 或：npm run serve        （等价于 go run ./cmd/server -addr :8080 -web ./web）
# 或：make run

# 2) 浏览器打开
#    http://127.0.0.1:8080/
```

页面与 API 同源时，“API Base URL”留空即可。若用 `python3 -m http.server` 单独托管 `web/`
或以 `file://` 打开，把 API Base 填成 `http://127.0.0.1:8080`（服务端已开启 CORS）。

## 测试

```bash
go test ./...            # Go 模拟器与 HTTP 接口测试（可加 -race）
npm test                 # Node 内置 test runner，运行 web/test/*.test.js（Node >= 18）
make test                # 两者都跑
```

已在本机验证：`go test -race ./...` 通过；`npm test` 29/29 通过；
并用 Playwright + Chromium 对真实页面跑通 24 项端到端检查（草稿故障/导出/切换/刷新/迁移 +
超时重发剧本/分列保留/仅失败重试/恢复后全绿/服务端 apply 计数）。

## Go 模拟接口

所有写请求都应携带稳定的 `idempotencyKey`（请求体字段或 `Idempotency-Key` 头）。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查与当前计数 |
| `POST` | `/api/sim/write` | 写入一个实验项；按当前故障规则延迟/拒绝/去重 |
| `GET` | `/api/sim/state` | 权威 `items`、逐次 `requests` 日志、故障规则与统计（差异定位数据源） |
| `POST` | `/api/faults` | 注入故障：`{scope:"global"|"key", key?, mode, delayMs, failAttempts}` |
| `DELETE` | `/api/faults?key=<key>` | 清除单键规则；不带 key 清除全部（模拟存储恢复） |
| `POST` | `/api/experiment/reset` | 清空 items/requests 与故障规则，开始新一轮实验 |

故障模式：

- `ok`：正常；`delayMs>0` 时可附加延迟。
- `timeout-once`：某 key 的**第一次**请求延迟（默认 1200ms，可用 `delayMs` 调整），写入在延迟前已落库；
  客户端超时后用同一幂等键重发，服务端去重并快速回放 `replay:true`。
- `timeout-always`：每次请求都延迟超过客户端超时；首次写入仍落库，重发只去重不再 apply。
  客户端会判定失败，而 `/api/sim/state` 显示 item 已存在 —— 这就是要定位的“超时但已落库”差异。
- `flaky-503`：前 `failAttempts` 次快速返回 503（可重试），之后成功。
- `quota`：返回 `507 QUOTA_EXCEEDED`，不落库（永久失败，客户端不重试）。
- `privacy`：返回 `503 STORAGE_DISABLED`，不落库（隐私模式禁用存储）。
- `error`：返回 `500 SIM_INTERNAL`。

错误信封统一为 `{"ok":false,"error":{"code":"...","message":"..."}}`；
成功响应包含 `ok / replay / attempt / seq / item`。每次 HTTP 尝试（含重发）都写入
`requests` 日志，字段含 `seq、idempotencyKey、key、attempt、faultMode、outcome、applied、delayMs`。

## 需求与实现对照

| 需求 | 实现位置与行为 |
| --- | --- |
| 模拟 IndexedDB / localStorage / 内存回退切换 | `web/js/storage/adapters.js` 三个 KV 适配器（IDB 用真实 IndexedDB 小封装，LS 用真实 localStorage，内存用 Map）；页面“存储引擎切换”卡片 + 能力探测 `detectCapabilities()`；切换经确认弹窗，草稿工作副本不销毁 |
| Go 接口模拟超时重发、供定位差异 | `internal/sim/write.go` 的 `timeout-once/timeout-always` + 幂等索引；`web/js/experiment/client.js` 用 `AbortController` 超时并以同一幂等键重发；`web/js/experiment/diff.js` 对照 runner 视图与 `/api/sim/state`，标出 `diverged-timeout-applied` |
| 容量不足 / 隐私模式时草稿仍可导出 | 导出是纯前端序列化（`DraftStore.exportJSON` + Blob 下载），不依赖任何存储写入；导出文件含草稿全文与每项持久化台账。E2E 在 quota 故障下验证下载文件 `persistence` 全为 `failed` 且正文完整 |
| 刷新提示不伪装持久化成功 | 每个单元状态为 `unconfirmed/durable/volatile/failed`，徽标与文案严格区分；失败永远是 `failed`（带错误码），不会变成成功；保存结果行如实汇总成功/失败数与错误码 |
| 存储能力变化先保住草稿、可导出后再切换 | `DraftStore.working` 与引擎解耦；切换弹窗列出当前风险单元并内置“先导出草稿”按钮，确认后仅改 `activeEngine`，内容保留 |
| 刷新前明确哪些内容只存在内存 | “刷新前安全检查”逐单元比对持久后端中的副本与当前工作值，分为 `safe / stale（旧副本）/ lost（仅内存或失败）`；“模拟刷新”给出水合报告；`beforeunload` 在有风险项时返回含单元名与导出建议的提示 |
| 隐私模式不把失败写成持久成功 | 故障闸门在 durable 适配器上抛 `STORAGE_DISABLED`，`saveAll` 捕获后置 `failed` 且 `engine=null`；Go 端 privacy 规则拒绝且不建幂等终态记录；Node 与 E2E 均断言 |
| 恢复存储后只迁移已确认内容 | `DraftStore.migrateConfirmed()` 只迁移 `state==='durable'` 的单元，写入的是确认时快照 `confirmedValue`；`unconfirmed/volatile/failed` 全部跳过并说明原因；按 `(draft,unit,target)` 幂等，目标已有相同值则不重写（测试断言 put 次数不增加） |
| 步骤失败后分别保留成功项/失败项 | `ExperimentRunner` 每步独立状态与轨迹；页面“成功项 / 失败项”两列常驻，汇总 chips 含成功/失败/调度次数；快照可 JSON 序列化 |
| 重试不得重复执行 | “重试失败项”只筛选 `failed` 步骤；成功步骤 `executions` 与客户端调用次数不变（Node 测试与 E2E 断言）；重试复用 `${runId}:${stepId}` 幂等键，Go 侧同一 key 只 apply 一次（E2E 断言 7 个 item、7 条 applied） |

## 推荐演练路径（约 2 分钟）

1. `go run ./cmd/server -addr 127.0.0.1:8080 -web ./web`，打开 `http://127.0.0.1:8080/`，
   右上角“Go 模拟接口：已连接”。
2. 在“① 草稿存储台”编辑三个单元，观察徽标为“仅内存·未保存”；直接点“导出草稿（JSON）”得到备份。
3. 故障场景切到“容量不足”，点“保存到当前引擎”：三项变红 `写入失败 QUOTA_EXCEEDED`，
   结果行明确“失败 3 项（失败项未记为持久成功）”；再次导出，台账如实记录 failed。
4. 切到“隐私模式禁用”，打开引擎卡片切到 IndexedDB 并保存，看到 `STORAGE_DISABLED`；
   再切到“内存回退”保存，徽标变为“仅内存·回退”（琥珀色，不是绿色持久化）。
5. 点“模拟刷新（不离开页面）”：报告列出三项“仅写入内存回退，刷新后丢失”；
   “立即刷新页面”会触发 `beforeunload` 离开确认。
6. 场景恢复“正常”，切回 IndexedDB 保存（三项变绿“已持久化”）；在迁移卡片选 localStorage，
   点“迁移已确认内容”，报告“已迁移 3 项”；可重复点击，第二次显示“已存在跳过 3 项”且不重写。
7. 切到“② 存储降级实验”，点“▶ 加载超时重发剧本并运行实验”：
   - 成功列 4 项：正常项、`timeout-resend`（第 1 次超时、第 2 次 `replay` 成功）、正常项、`flaky-503`（503 后重发成功）；
   - 失败列 3 项：`quota`（507）、`privacy`（503）、`timeout-lost`（两次均超时，客户端判失败）。
8. 看“差异定位”表：`timeout-lost` 行被标为 **差异·超时已落库**，解释“客户端判定 TIMEOUT，但服务端
   revision=1 已存在”；右侧 Go 服务端状态的请求日志显示 `#8 exp:timeout-lost attempt=1 ... applied`
   与 `#9 ... attempt=2 ... deduped`。
9. 点“重试失败项（保留故障）”：只有失败列三项再次调度（调度次数 2），成功列仍为“调度 1 次”。
10. 点“清除故障后重试失败项（模拟存储恢复）”：三项转成功，共 7/7；差异表变为 `consistent=7`；
    服务端统计 `items=7 requests=17 applied=7 deduped=5 rejected=4`（拒绝计数来自两轮故障内重试），
    每个实验 key 的 `revision` 始终为 1。

## 设计说明

- **诚实状态优先**：前端所有“已保存”文案都以适配器回执为准；内存适配器回执 `durable:false`，
  因此内存保存只会得到 `volatile` 状态，UI 不会给绿色持久化徽章。
- **纯逻辑与 DOM 解耦**：`draft-store.js`、`runner.js`、`client.js`、`diff.js`、`adapters.js`
  都不依赖真实 DOM（fetch/IndexedDB/Storage 均可注入），因此 29 个 Node 用例可以在无浏览器环境
  覆盖全部关键规则；`app.js` 只负责渲染与事件转发，其行为由 Playwright E2E 兜底。
- **Go 侧并发安全**：模拟器用互斥锁保护 maps 与日志；延迟在锁外等待，超时断连不影响写入落库，
  并有 `internal/api/handler_test.go` 用“客户端 40ms 超时取消 + 轮询状态 + 同键重放”验证。
- **零第三方依赖**：Go 仅用标准库；前端无构建步骤、无 npm 依赖，Node 自带测试运行器即可。
