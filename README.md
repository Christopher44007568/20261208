# 层级数据表格编辑器（Hierarchical Table Editor）

支持父子层级、列固定、批量编辑的数据表格。Go 提供请求处理器与空结果样例，
原生 HTML/CSS/JS 提供前端，无构建步骤。

## 快速开始

```bash
make run              # 构建并监听 :8080，托管 web/ 静态资源
# 或
go run ./cmd/server --addr :8080 --web web
```

打开 http://localhost:8080 即可使用。首次加载会自动创建一个隔离会话并写入
`localStorage`，刷新页面后继续同一会话。

## 验证

```bash
make test             # Go 单元测试（表模型 + HTTP 处理器）
make race             # 带 -race 的并发测试
make smoke            # API 端到端冒烟（需要先启动服务器，见 scripts/smoke.py）
make ui               # Playwright 浏览器交互测试（固定列/折叠/拖拽/批量/跳过/取消）
```

## 目录结构

```
cmd/server/main.go          HTTP 入口，静态资源 + /api 分流
internal/table/             纯领域模型，无 HTTP 依赖
  model.go                  Record / Column / Aggregate / Table
  store.go                  会话级互斥锁、深拷贝快照、撤销栈、聚合缓存
  tree.go                   父子遍历、环检测、后代集合、祖先链
  aggregate.go              全量/局部聚合重算（隐藏节点仍参与）
  move.go                   事务化跨层移动、引用完整性、受影响集合
  edit.go                   选择、批量编辑（部分失败仅保留失败项）
  flow.go                   撤销、跳过原因、任务取消、视图序列化
  seed.go                   示例列与三层示例树
internal/handler/           会话管理器与 HTTP 处理器
web/                        index.html / styles.css / app.js
scripts/smoke.py            API 冒烟测试
scripts/ui-test.mjs         Playwright UI 测试
```

## 关键不变量及其实现

- **折叠后选择保留**：折叠/筛选只是前端视图状态（`state.collapsed`、`state.filter`），
  选择状态由服务端 `Record.Selected` 持久化，视图操作不触发任何选择清除；重新展开后复选框依旧勾选。
- **跨层移动无半移动结构**：`Store.Move` 在单个会话互斥锁内先做全部校验（目标存在、环检测），
  再保存快照并修改；移动后再次校验引用完整性，失败立即 `restoreSnapshot` 整体回滚，成功才压入撤销栈。
- **只重算受影响聚合**：移动后仅对“移动子树 + 旧祖先链 + 新祖先链”执行后序重算并合并进聚合缓存，
  无关分支（如测试中的 `r2-1`）不会被重算。
- **引用随移动保持可解析**：引用以记录 ID 存储，移动只改 `ParentID`，不会让悬空引用产生；
  视图返回每个节点的当前 `paths`，前端展示移动后的新位置。
- **批量编辑失败只保留失败项**：先纯读校验全部条目，任一失败则完全不应用数据，
  并把选择集合改成“仅失败 ID”；HTTP 返回 `207 Multi-Status` 与逐条原因，前端侧栏只列出失败项。
- **撤销恢复原层级**：每次变更前压入深拷贝快照，`Undo` 整体恢复记录（含 `ParentID/ChildOrder`）、
  选择与聚合版本。
- **筛选隐藏节点仍参与聚合**：聚合始终遍历完整树，后端没有筛选概念；前端隐藏行只是 `display:none`。
- **跳过必须记录原因**：`Skip` 对空原因返回 `ErrSkipNoReason`（HTTP 400），原因写入 `SkipReason` 并清除选择。
- **取消流程**：`Cancel` 置位后，移动/批量/跳过/选择均返回 `ErrTaskCancelled`（HTTP 409），数据保持不变，
  `Resume` 后恢复可写。
- **并发隔离**：每个会话一个独立 `Store`（独立互斥锁、撤销栈、数据），同会话请求串行化，
  不同会话互不影响；`-race` 与 50 并发移动测试覆盖该保证。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/empty` | 空结果样例：`records=[]`、`aggregates=[]`、列定义、`version=0` |
| POST | `/api/sessions` | 创建隔离会话，返回 `sessionId` |
| GET | `/api/sessions/{id}/table` | 当前表（记录、列、聚合、路径、版本） |
| POST | `/api/sessions/{id}/reset` | 重置为空表样例 |
| POST | `/api/sessions/{id}/move` | 事务化跨层移动 `{recordId,newParentId}` |
| POST | `/api/sessions/{id}/selection` | 设置选择 `{ids,selected}` |
| POST | `/api/sessions/{id}/batch` | 批量编辑；部分失败返回 207 与失败明细 |
| POST | `/api/sessions/{id}/undo` | 撤销上一变更（恢复含层级的完整快照） |
| POST | `/api/sessions/{id}/skip` | 跳过对象 `{recordId,reason}`，原因必填 |
| POST | `/api/sessions/{id}/cancel` | 取消当前流程 |
| POST | `/api/sessions/{id}/resume` | 重新开始流程 |

错误状态码：`400` 参数/跳过原因问题、`404` 会话或记录不存在、
`409` 流程已取消或无可撤销、`422` 环移动或引用断裂。

## 前端交互

- 名称列左固定、备注列右固定（CSS `position: sticky` + 分隔阴影）。
- 箭头折叠/展开子树；行可拖拽到另一行上完成跨层移动。
- 工具栏支持筛选、批量编辑、撤销、跳过、取消、恢复与空表样例。
- 批量侧栏逐行填写字段与引用；失败时只保留失败项并展示原因，可修正后重试。
