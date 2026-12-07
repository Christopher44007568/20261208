# 事件监听归属审计 — 字段契约

浏览器侧（`browser/src/schema.js`）与 Go 本地服务（`service/model.go`）共享
同一份 camelCase 字段约定。当前 `schemaVersion = 1`。

## 归属与去重标识

- `attributionKey`：诊断归属键，由 `taskId`、`unloadPhase`、`targetType`、
  `eventType` 与注册位置哈希 `location.hash` 拼接。同一注册位置的重复挂载、
  场景重跑都映射到同一个键，诊断只 upsert，不重复累计。
- `physicalKey`：物理监听器身份，由 `targetType`、`targetId`、`eventType`、
  `listenerKey`、捕获阶段组成。多个实例注册同一物理监听器时做引用计数。
- `location.hash`：对 `file|line|column|function` 的 FNV-1a 32 位哈希，
  跨进程稳定；位置信息不完整时仍保留 `unknown-*` 占位，不伪造栈帧。

## 诊断记录约定字段

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `attributionKey` | string | 归属键，诊断主键 |
| `physicalKey` | string | 物理监听器键 |
| `taskId` | string | 归属任务 |
| `instanceId` | string | 挂载实例 |
| `unloadPhase` | string | 卸载阶段，缺省 `default` |
| `targetType` | `window`/`document`/`element`/`worker` | 监听目标类型 |
| `targetId` | string\|null | 目标标识，可空但不得伪造 |
| `workerId` | string\|null | Worker 目标对应的 Worker 标识 |
| `eventType` | string | 事件名 |
| `listenerKey` | string | 监听器函数稳定标识 |
| `capture` | boolean | 是否捕获阶段 |
| `location` | object | `file/line/column/function/hash`，允许部分为 null |
| `status` | `active`/`cleaned`/`retained`/`worker-terminated` | 当前状态 |
| `occurrenceCount` | number | 当前任务运行轮次内的注册次数，重跑归零 |
| `remainingOwners` | number | 仍持有该物理监听器的实例数 |
| `firstSeenAt` / `lastSeenAt` | string(ISO8601) | 首次/最近观测时间 |

## 事件记录（导入/重放）

`kind` 取值：`register`、`remove`、`worker-create`、`worker-terminate`、
`task-rerun`。

- `register`/`remove` 必填：`schemaVersion, kind, taskId, instanceId,
  targetType, eventType, listenerKey, location`。
- Worker 记录额外携带 `targetId`（workerId）与 `epoch`。

## 失败语义

- 缺必填字段、未知枚举、版本不符：`AUDIT_VALIDATION_FAILED`
  （不可恢复），进入 invalid 队列，拒绝入库，不伪造成功值。
- 依赖未满足（任务未注册、Worker 未注册、终止事件先于创建）：
  `AUDIT_DEPENDENCY_MISSING`（可恢复），进入 recoverable 队列，
  依赖到达后可重试 `drainRecoverable`。
- Worker 已终止后的旧 `epoch` 事件：标记 stale，单独存放，
  不进入当前记录。

## Go 服务 HTTP 约定

| 方法与路径 | 行为 |
| --- | --- |
| `GET /healthz` | 返回 `status` 与 `schemaVersion` |
| `POST /ingest` | 接收诊断信封，按 `attributionKey` upsert，返回 `received/upserted/created/updated/rejected/errors` |
| `GET /diagnostics?status=&taskId=` | 按状态/任务过滤诊断 |
| `GET /recoverable?kind=` | 查看 recoverable/invalid/stale 队列与计数 |
| `POST /enqueue` | 上传暂不可处理记录到可恢复队列 |
| `GET /snapshot` | 输出当前全量约定字段快照 |

服务只写入 `AUDIT_SNAPSHOT_PATH`（默认 `service/data/` 下的新文件），
不修改仓库中任何已有草稿。
