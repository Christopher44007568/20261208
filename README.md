# 多维筛选查询构建器

嵌套式多维筛选查询工作台：在递归分组中组合字段、运算符、数值/日期区间和
AND/OR 组间关系；对规则冲突、空分组、无效值和组引用循环给出稳定节点 ID
与路径级诊断。本地 24 条样例的结果数量随编辑即时更新，Go 本地接口桩可切换
健康/失败响应并支持重试；保存、撤销、取消和离开视图均有明确的状态隔离。

## 快速开始

```bash
# 一键运行全部本地验证：生成样例模块、Node 测试、Go 测试、Go E2E
./scripts/run-tests.sh

# 启动 Go 服务（同时托管 web/ 前端和 data/samples.json）
go run .
# 或：npm start
```

打开 <http://127.0.0.1:18032>。默认端口选择 `18032` 以避开本机常见的 `8080`
占用；可用环境变量覆盖：

```bash
ADDR=127.0.0.1:19032 SAVE_LATENCY_MS=0 STUB_MODE=healthy go run .
```

环境变量：

- `ADDR`：监听地址，默认 `127.0.0.1:18032`。
- `SAVE_LATENCY_MS`：保存接口人为延迟，默认 `450ms`，用于观察“保存返回前保持未完成”。
- `STUB_MODE`：`healthy`（默认）或 `failure`。

## 已实现的关键行为

| 需求 | 实现位置与行为 |
| --- | --- |
| 嵌套字段、运算符、数值区间、组间关系 | `web/js/model.js`、`web/js/schema.js`、`web/js/render-tree.js`；分组支持 AND/OR、条件、子分组和“引用分组”。 |
| 即时结果数量 | `web/js/evaluator.js` 在每次输入/变更后同步计算，右侧计数、匹配行和增量统计立即刷新。 |
| 路径级诊断 | `web/js/validator.js` 生成 `code/nodeId/path/fieldPath/message/suggestion/relatedPath/cycle`；诊断列表点击后高亮并滚动到节点。 |
| 规则冲突 | 同一 AND 路径上的互斥数值区间/相等约束会同时标记两个条件节点，并给出关联路径；OR 分支中的备选约束不误报。 |
| 空分组/无效值/反向区间 | 空组标记 `empty_group`；非数值、缺边界、`min > max`、未知字段、不兼容运算符均定位到节点或具体字段路径。 |
| 循环依赖 | 引用节点构成组依赖图，DFS 找到回边后在闭合引用节点报告 `cyclic_dependency`，包含环上的组 ID、引用 ID 和路径；求值被阻断。 |
| 只重算相关结果 | `IncrementalQueryEvaluator` 按节点内容和子节点缓存键缓存匹配 ID 集合；修改一个条件后仅该条件与祖先分组重算，兄弟子树复用。 |
| Go 健康/失败桩与本地重试 | `internal/stub` + `POST /api/stub/mode`；`POST /api/builder/evaluate` 在失败模式返回 `503 BUILDER_STUB_FAILURE`，前端保留本地结果并提供“本地重试”。 |
| 保存不改变结果选择 | 保存只追加 `GET/POST/DELETE /api/queries` 快照和已保存列表；不替换当前查询、不清空 `selectedRecordId`、不重置结果行高亮。 |
| 撤销恢复位置与校验状态 | `web/js/history.js` 保存查询快照和选中节点；移动、增删、模板、字段编辑会话均可撤销/重做；诊断由查询重新派生，因此位置和校验状态一起恢复。 |
| 取消与离开隔离 | `web/js/async-guard.js` 的 `CancellableTask` 使用 `AbortController` 和会话令牌；取消任务或切换到“已保存查询/本地样例”会作废旧请求，迟到响应不能写回界面。 |
| 重复保存防重入 | 保存期间按钮禁用并显示 `保存中…`、`data-state="saving"`、`aria-busy="true"`；控制器 `saveInFlight` 守卫使重复调用复用未完成状态，成功返回前徽章不增加。 |

## 页面操作

- 顶部右侧“切换健康 / 切换失败 / 刷新状态”控制 Go 接口桩。
- 节点卡片支持字段、运算符、区间、枚举多选、AND/OR 和引用目标编辑。
- 每个分组可添加条件、子分组或引用分组；非根节点可上移、下移、删除或拖动到其他节点前后/分组内部。
- “路径级诊断”中的每条诊断都可点击定位；问题节点带红色边框，循环闭合节点带循环高亮。
- “Go 接口桩联调”可调用服务端求值、取消任务、失败后重试，并查看原始 JSON 响应。
- 结果表行可点击选择；保存查询不会改变该选择。
- “已保存查询”页可刷新、载入快照（显式替换当前构建）或删除。
- 模板下拉提供“健康嵌套样例 / 冲突空组无效值 / 循环依赖样例 / 空白根分组”。

常用自动化钩子：页面加载后可在浏览器控制台使用 `window.__QB__`，其中包括
`getState()`、`loadTemplate(id)`、`focusNode(id)`、`switchView(view)`、
`undo()`、`redo()`、`saveQuery()`、`runServerQuery()`、`cancelServerTask()`、
`changeStubMode(mode)` 和 `evaluator`。主要元素带有 `data-testid`，例如
`query-tree`、`diagnostic-list`、`result-count`、`result-tbody`、
`save-query-button`、`stub-failure`、`run-server-query`、`cancel-server-query`
和 `saved-list`。

## 目录结构

```text
main.go                         Go 入口：嵌入 web/ 与 data/samples.json
data/samples.json               10 个字段元数据 + 24 条本地样例（单一数据源）
scripts/sync-sample-data.mjs    生成 web/js/sample-data.generated.js
scripts/e2e-go.mjs              真实启动 Go 二进制的 API/重试/取消/保存 E2E
scripts/run-tests.sh            全量验证入口
internal/builder/               Go 查询模型、路径校验、环检测和求值
internal/stub/                  健康/失败接口桩状态机
internal/store/                 保存查询内存存储
internal/api/                   HTTP 路由、JSON 信封、延迟与取消感知
web/index.html                  页面骨架与测试钩子
web/styles.css                  响应式界面和诊断/节点/状态样式
web/js/schema.js                字段类型与运算符元数据
web/js/model.js                 节点工厂、默认查询和问题/循环模板
web/js/path-utils.js            稳定节点查找、遍历和 JSON 风格路径
web/js/predicates.js            数值、日期、文本、枚举、标签谓词
web/js/validator.js             路径级诊断、规则冲突和循环依赖
web/js/evaluator.js             纯函数求值与依赖键增量缓存
web/js/tree-ops.js              移动/删除/跨层级拖放纯操作
web/js/history.js               撤销/重做快照栈
web/js/async-guard.js           代际令牌和 AbortController 任务
web/js/api.js                   Go HTTP 客户端与 ApiError
web/js/render-tree.js           递归节点树渲染和焦点恢复
web/js/render-panels.js         诊断、结果、样例、保存列表渲染
web/js/app.js                   控制器、事件委托、视图和异步状态
web/test/*.test.mjs             Node 内置测试：引擎、历史、异步、树操作、API
```

## HTTP API

所有 JSON 接口使用 `{"ok":true,"data":...}` 成功信封；失败使用
`{"ok":false,"error":{"code","message","retryable","details"}}`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/healthz` | Go 进程存活检查。 |
| `GET` | `/api/stub` | 返回接口桩当前 `healthy/failure` 状态。 |
| `POST` | `/api/stub/mode` | 请求体 `{"mode":"healthy"|"failure"}` 切换响应。 |
| `GET` | `/api/samples` | 返回字段元数据和 24 条样例。 |
| `POST` | `/api/builder/evaluate` | 请求体 `{query,delayMs}`；失败桩模式返回 503，健康模式返回 Go 计数、匹配行和路径诊断。 |
| `GET` | `/api/queries` | 列出已保存查询快照。 |
| `POST` | `/api/queries` | 保存 `{name,query,resultCount,total,selectedRecordId}`；受 `SAVE_LATENCY_MS` 影响。 |
| `DELETE` | `/api/queries/{id}` | 删除保存快照；不存在返回 404。 |
| `GET /` | `/web` embedded assets | 托管前端，无外部 CDN 或构建步骤。 |

前端本地引擎是结果计数的即时来源；Go 求值器使用同一份 `data/samples.json`
和同一套闭区间/运算符语义，`scripts/e2e-go.mjs` 断言默认查询两侧都为 8 条。

## 测试与验证

```bash
npm test                         # 17 个 Node 内置测试
go test ./...                    # Go 引擎、环路径、API 桩和保存生命周期
npm run e2e                      # 构建并启动临时 Go 服务执行 E2E
./scripts/run-tests.sh          # 以上全部 + go vet + gofmt
```

已在本机使用真实 Chromium 执行过交互冒烟：默认计数 8、问题模板 4 条诊断、
诊断定位、撤销/重做、单节点增量重算、结果行选择、保存 pending/防重入、
桩 503→健康重试、显式取消、离开视图取消以及循环路径展示均通过；浏览器中的
`net::ERR_ABORTED` 是取消在途查询的预期结果。
