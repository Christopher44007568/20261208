# 约束流程图编辑器 (Constrained Flowchart Editor)

带条件约束的流程图编辑器：连线可表示**顺序 (sequence)**、**互斥 (mutex)**
和**回退 (fallback)**。连线变化后即时检测不可达节点、互斥冲突和回退环；
批量调整以单事务提交并可整体撤销；折叠节点不改变语义；示例运行只高亮
当前规则版本的连线；每一处差异都可回溯到原对象。Go 语言实现的本地 HTTP
服务为“约束流程图流程”按调用先后返回审计记录并保留必要元数据。

## 运行

```bash
go run ./cmd/server -addr :8080 -web web
# 浏览器打开 http://localhost:8080/
```

## 架构

```
cmd/server/main.go            入口，启动 HTTP 服务
internal/model/model.go       节点/连线/规则/事务/差异/审计记录领域模型
internal/engine/validator.go  校验引擎：不可达、互斥冲突、回退环、重复连线
internal/engine/run.go        示例运行：按规则当前版本决定路径与高亮
internal/store/store.go       事务执行、差异收集、快照撤销栈
internal/store/seed.go        种子图（覆盖全部约束场景）
internal/server/server.go     HTTP 路由 + 按调用顺序的审计中间件
web/                          原生 JS + SVG 前端（无构建步骤）
```

## 约束规则

| 诊断代码 | 级别 | 含义 |
| --- | --- | --- |
| `NODE_UNREACHABLE` | warning | 从 `start` 类型节点沿顺序/回退边 BFS 不可达 |
| `MUTEX_CONFLICT` | error | 互斥边两端之间已存在顺序/回退流通路径 |
| `FALLBACK_CYCLE` | error | 有向环中包含回退边（回退环） |
| `SEQUENCE_CYCLE` | error | 纯顺序边构成的有向环 |
| `EDGE_DUPLICATE` / `EDGE_KIND_CONFLICT` | error | 重复或同节点对类型冲突的连线 |
| `EDGE_ENDPOINT_MISSING` / `EDGE_SELF_LOOP` | error | 端点不存在或自环 |
| `RULE_UNKNOWN` / `RULE_VERSION_UNKNOWN` | warning | 连线绑定的规则/版本不存在 |

互斥边不参与流通，因此既不会制造可达性，也不会让节点“被互斥连接后可达”。
每条诊断都带 `nodeIds` / `edgeIds` 引用，前端点击诊断即可定位并高亮原对象。

## 事务与撤销

- `POST /api/transactions` 接收一组 op（增删节点、增删连线、改布局、切规则版本），
  在私有副本上依次应用：任一 op 出现结构性错误则整批回滚，返回 `409`，
  图状态保持不变；仍返回已产生的 `diffs`，每个 diff 带对象类型、对象 ID、
  `before`/`after` 快照，失败步骤的差异同样可回溯到原对象。
- 提交成功时压入整图快照（含坐标、尺寸、折叠状态），撤销栈上限 50。
- `POST /api/undo` 弹出最近一个快照，**同时恢复连接与布局**，并返回被撤销的 txId。
- 语义级冲突（回退环、互斥冲突等）不阻止提交，而是通过诊断返回，
  允许用户在画布上看到并继续修正；结构性错误才会整事务拒绝。

## 折叠语义

折叠只是展示状态：被折叠组的子节点在画布上隐藏，但校验与运行完全忽略
`collapsed` 字段。折叠/展开本身也走事务，因此撤销会连同布局一起恢复。

## 规则版本与示例运行

顺序连线可绑定 `ruleId` + `ruleVersion`。`POST /api/run` 从 start 节点执行：

- 绑定版本等于规则当前版本 → 边可通过，进入 `takenEdges`（前端绿色高亮）；
- 绑定版本存在但不是当前版本 → `staleEdges`（前端灰色，不高亮）；
- 无规则绑定的边始终可通过；互斥边从不参与运行；
- 遇到已访问节点（如回退环）以 `cycle_terminated` 终止，防止死循环。

## 审计记录

审计中间件为每个 HTTP 调用追加一条记录，`GET /api/records` 严格按调用先后
（seq 递增）返回，包含时间、方法、路径、状态码、耗时，以及事务请求的
`txId`、是否提交、op/diff 数量等必要元数据。记录环形缓冲上限 500 条。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/graph` | 当前图（深拷贝） |
| GET | `/api/diagnostics` | 即时校验结果 |
| POST | `/api/transactions` | 单事务提交一批 op |
| POST | `/api/undo` | 撤销最近一个事务 |
| POST | `/api/run` | 示例运行，返回高亮/过期边 |
| GET | `/api/records` | 按调用先后的审计记录 |

## 测试

```bash
go test ./...                 # 引擎、事务、HTTP 审计的单元测试
node --check web/*.js         # 前端语法检查
node web/smoke/smoke.js       # DOM 桩冒烟测试（需先启动服务，可用 BASE 改地址）
```
