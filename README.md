# 文档引用图编辑器 · 结构化引用图更新器

一个全栈的文档引用图编辑器：章节（`chapter`）、术语（`term`）、附件（`attachment`）三类节点
通过稳定的**业务编号**（如 `CH-002`、`TERM-001`、`ATT-001`）建立**有向、可双向追溯**的引用。
后端用 Go 标准库实现“结构化引用图更新器”（领域核心 + HTTP + `go:embed` 前端），前端是原生
HTML/CSS/ES Module + 手写 SVG，图谱视图与列表视图共享同一份服务端提交快照。

默认监听 `127.0.0.1:18026`，打开 <http://127.0.0.1:18026> 即可使用。

## 需求与实现对应

| 任务要求 | 实现位置与行为 |
| --- | --- |
| 章节、术语、附件建立双向引用 | `internal/refgraph/model.go` 的 `Node.Kind` 三类节点；`Reference` 为有向边；前端图谱按“章节→术语→附件”三列布局并绘制箭头，详情面板同时列出“入向引用（依赖该目标）”与“出向引用”，列表给出 `发起方 → 目标` 方向列 |
| 本地测试更新器时，Go 接口桩按相同业务编号匹配数据，异常给出原因 | `GraphRepository` 接口（`repository.go`）定义 `NodeByBizNo/Snapshot/Replace`；`internal/refgraph/stub_test.go` 的 `stubRepository` 是手写接口桩，用 `map[bizNo]Node` 按**完全相同的业务编号**匹配，未命中返回带中文原因的 `ReasonError`；`TestUpdaterRunsAgainstInterfaceStub`、`TestStubCommitFailureLeavesNoHalfCompletedGraph` 覆盖 |
| 重命名目标只更新有效引用，循环引用与悬空目标分别标记 | `Updater.Rename`（`updater.go`）只改写 `status=valid` 的入向链接文本（旧名→新名子串替换）；循环链接冻结不改写并进入“循环隔离”清单；悬空目标在健康摘要与结果弹窗中单独成区，原因明确 |
| 循环和悬空引用分别隔离 | 分类器 `classify.go` 用 Tarjan SCC 判定环上的边（自引用也算循环），目标业务编号匹配不到的边判为 `dangling`；两类边在 SVG 上分别为橙色虚线（`status-circular` + `循环` 徽标）与红色点虚线（`status-dangling` + `悬空` 徽标 + 底部黑色幽灵节点），列表与弹窗均有独立标记和原因 |
| 撤销重命名恢复原目标与引用文本 | 每次成功变更前把整份快照压入 `UndoEntry`；`Updater.Undo` 精确恢复快照（原节点名、原引用文本、原分类）。重命名结果弹窗内有“撤销重命名”，顶栏有全局“撤销”，HTTP `POST /api/undo` |
| 删除目标前列出全部依赖 | `GET /api/dependencies?bizNo=` 返回全部入向引用（含发起方名称/类型、引用文本、状态）；删除弹窗先加载并逐条列出依赖与数量，用户确认后才 `POST /api/delete` |
| 新增引用自动显示方向 | 新增弹窗选择发起方/目标后实时渲染方向预览（类型徽标 + 名称 + `→`），可交换方向；提交后新边立即以对应状态的箭头 marker 渲染，成功提示包含方向文案 |
| 同步两个视图，任意步骤失败不显示半完成 | 服务端每个更新都在**私有深拷贝**上完成“校验→改写→分类→`Replace` 原子提交→记录撤销”，提交失败/校验失败时已提交快照不变（有桩注入提交失败的回归测试）；前端 `sync.js` 的 `commitSnapshot` 只接受完整快照，`adoptState` 一次性替换状态后 `renderAll()` 同时重绘图谱、表格、详情、 chips，绝不做乐观分片更新；失败只弹原因 toast，弹窗/版本/画布保持原状 |

## 目录结构

```
go.mod                          模块 refgraph-editor（仅 Go 标准库，无第三方依赖）
cmd/server/main.go              HTTP 入口、-addr/-port/PORT、访问日志、优雅关闭
internal/refgraph/              纯领域核心（不依赖 HTTP）
  model.go                      Node/Reference/GraphData/结果类型 + 确定性示例数据
  errors.go                     ReasonError（code + 中文原因）与错误码
  classify.go                   悬空判定、Tarjan SCC 循环判定、健康聚合
  repository.go                 GraphRepository 接口 + 并发安全 MemoryRepository + 深拷贝
  updater.go                    结构化引用图更新器：Rename/Add/Delete/Undo/Reset/Dependencies
  updater_test.go               领域行为、原子性与并发串行化测试
  stub_test.go                  接口桩：按业务编号匹配、异常原因、提交失败回滚
internal/server/
  server.go                     路由、JSON 编解码、错误→HTTP 状态映射、go:embed 静态资源
  server_test.go                HTTP 全流程与错误码测试
  webassets/                    前端（嵌入二进制）
    index.html                  顶栏/双视图/三个弹窗/Toast 结构与 data-testid 钩子
    styles.css                  深色顶栏、卡片、SVG 图谱样式、响应式（≤640px 无横向溢出）
    graph-view.js               三列布局、贝塞尔几何、循环/悬空车道分离、避碰标签、SVG 渲染
    sync.js                     快照完整性闸门（双视图原子采纳）
    app.js                      控制器：API、状态采纳、弹窗、表格/详情、事件委托
scripts/
  frontend-test.mjs             无依赖 Node 测试（DOM/SVG 桩 + 纯逻辑，13 项检查）
  smoke.sh                      对运行中服务的 curl+jq 接口冒烟（22 项断言）
  e2e.mjs                       Playwright 浏览器验收（40 项检查 + 截图，可选）
```

## 快速开始

```bash
go run ./cmd/server                 # 默认 127.0.0.1:18026
# 或换端口：
go run ./cmd/server -addr :8080
PORT=8080 go run ./cmd/server      # 仅在使用默认 -addr 时生效
```

浏览器打开对应地址。示例图包含 7 个真实节点与 9 条引用：

- 有效 4 条：`R-1001`（CH-001→CH-002）、`R-1005`（CH-003→ATT-002）、`R-1006`（CH-003→ATT-001）、`R-1008`（ATT-001→CH-001）
- 循环 4 条：`CH-001 ↔ TERM-001`（R-1002/R-1009）、`CH-002 ↔ TERM-002`（R-1003/R-1004）
- 悬空 1 条：`R-1007` 指向不存在的业务编号 `ATT-900`（图谱底部显示黑色幽灵节点）

## 测试与验证

```bash
# 后端单元 + HTTP 测试（含 -race 并发与接口桩用例）
go test -race ./...

# 前端纯逻辑测试（无需浏览器/依赖，Node 直接运行）
node scripts/frontend-test.mjs

# 接口冒烟：先启动服务，再运行（BASE 可指向任意地址）
go run ./cmd/server -addr 127.0.0.1:18026 &
bash scripts/smoke.sh                         # 默认 BASE=http://127.0.0.1:18026/api
BASE=http://localhost:8080/api bash scripts/smoke.sh

# 浏览器端到端验收（使用本机 Playwright + 缓存 Chromium；
# 也可通过 PLAYWRIGHT_MODULE / CHROME_EXE / BASE_URL 覆盖）
node scripts/e2e.mjs
```

`scripts/e2e.mjs` 覆盖：种子 4/4/1 标记与 9 条边样式、双视图同源、CH-002/CH-001 两次重命名的
有效更新与循环隔离、撤销恢复文本与版本、删除 ATT-001 的依赖列表（R-1006/数据导出）、删除后
悬空数变 2 与幽灵节点、撤销删除、新增 `R-1010`（CH-003→TERM-001）方向箭头、列表中循环边保持
旧文本、空名称失败时弹窗不开/版本不变/画布不变、420px 移动端无横向溢出，并输出截图到
`/tmp/refgraph-e2e-shots/`。

## HTTP API

所有写接口返回 `{ "result": ..., "state": GraphData }`；`GraphData` 是两个视图共用的完整快照：
`{ version, nodes[], references[], health{validCount,circularCount,danglingCount,circularRefs,danglingRefs}, canUndo, undoLabel }`。
错误返回非 2xx 与 `{ "error": "中文原因", "code": "invalid_input|not_found|conflict|repository" }`。

| 方法与路径 | 请求体 / 参数 | 说明 |
| --- | --- | --- |
| `GET /api/state` | — | 当前完整图快照与健康统计 |
| `GET /api/dependencies?bizNo=CH-002` | query `bizNo` | 删除前列出该目标的全部入向依赖 |
| `POST /api/rename` | `{"bizNo":"CH-002","newName":"登录与身份验证"}` | 原子重命名；返回 `updated[]`（含 oldText/newText）、被隔离的 `circular[]` 与最新 `health` |
| `POST /api/references` | `{"sourceBizNo":"CH-003","targetBizNo":"TERM-001","text":""}` | 新增有向引用；`text` 留空时默认取目标名；返回 `reference` 与 `direction` |
| `POST /api/delete` | `{"bizNo":"ATT-001"}` | 删除节点：出向引用一并移除，入向引用保留并隔离为悬空；返回两类 ID |
| `POST /api/undo` | `{}` | 撤销最近一步（重命名/新增/删除），恢复快照 |
| `POST /api/reset` | `{}` | 重置为 v1 示例数据并清空撤销历史 |
| `GET /healthz` | — | 存活探针 |
| `GET /`、`/app.js`、`/graph-view.js`、`/sync.js`、`/styles.css` | — | `go:embed` 打包的前端资源 |

示例：

```bash
curl -s localhost:18026/api/rename -H 'Content-Type: application/json' \
  -d '{"bizNo":"CH-002","newName":"登录与身份验证"}' | jq '.result, .state.health'
```

## 核心语义说明

- **业务编号是匹配键**：重命名只改 `Node.Name`，`BizNo` 永不变；更新器与接口桩都按相同业务编号
  匹配节点与引用端点，避免按显示名匹配造成的误改。
- **分类优先级**：目标业务编号缺失 → `dangling`（悬空，隔离）；两端存在且边位于强连通分量环上
  （或自引用）→ `circular`（循环，隔离）；其余 → `valid`。环检测为 Tarjan SCC，种子中两个互引对
  恰好产生 4 条循环边。
- **重命名改写规则**：仅对指向该目标的 `valid` 边，把引用文本中的旧目标名替换为新名（保留前后
   citation 措辞），并刷新该边的冗余目标名；`circular` 边的文本与缓存名称完全冻结，从而在列表与
  图谱中都能看到“旧引用文本仍被隔离保留”。
- **删除规则**：先通过依赖接口展示全部入向依赖；确认后删除节点及其**出向**引用，入向引用保留并
  因目标缺失自动转为悬空（如图中删除 `ATT-001` 后 `R-1006` 变悬空、出现 `ATT-001` 幽灵节点）。
  整步可撤销。
- **原子性**：`Updater` 用互斥锁串行化；每次变更基于 `Snapshot()` 的深拷贝构造 `next`，全部步骤
  成功后才调用 `GraphRepository.Replace`（`MemoryRepository` 在写锁内整体替换并再次深拷贝），随后
  才记录撤销项。仓库提交失败时返回 `ErrRepository` 原因，历史与已提交状态均不变；`stub_test.go`
  用可注入 `commitErr` 的接口桩验证了这一点。
- **双视图同步**：前端没有独立的“图谱状态/列表状态”，所有渲染都来自 `S` 这一个快照；写接口成功
  后经 `commitSnapshot` 完整性校验再 `adoptState`，一次 `renderAll()` 同步图谱 SVG、节点表、引用表、
  详情面板与健康 chips。任何失败路径都不会替换 `S`，因此两个视图不可能呈现半完成状态。

## 本机验证记录

- `go test -race ./...`：`internal/refgraph` 12 个用例（含 3 个接口桩用例）、`internal/server` 7 个用例全部通过。
- `node scripts/frontend-test.mjs`：13 项 DOM/SVG 桩与纯逻辑检查全部通过。
- `bash scripts/smoke.sh`：22 项 curl+jq 断言全部通过。
- `node scripts/e2e.mjs`：40 项 Playwright 浏览器检查全部通过，控制台无错误；另用本任务早期场景
  脚本（修正其选择器/计数笔误后）对本实现复跑，37 项全部通过。
