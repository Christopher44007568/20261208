# 层级表头映射冲突台

多级表头与目标字段的映射工作台：建立字段映射，并分别检测 **重复目标、缺失字段、类型不兼容**
三类冲突；支持表头分组拖拽、按字段身份保持映射、批量应用前预览受影响字段、撤销恢复原表头
与映射，以及多入口并行时的只读历史。

## 技术栈与目录

- Go 1.27 标准库后端，无第三方依赖：
  - `internal/mapping`：表头树、绑定、冲突检测、快照/撤销、历史、请求记录
  - `internal/api`：HTTP 接口桩，记录每个请求的来源与异常原因
  - `cmd/server`：服务入口
- 原生 HTML/CSS/JS 前端（`web/`，无需构建）：拖拽、冲突台分页签、受影响字段表、只读历史
- `test/e2e.test.mjs`：Node 内置 test runner 的端到端测试（动态申请空闲端口）

## 运行

```bash
go run ./cmd/server            # 默认监听 :8080，可用 ADDR=:端口 覆盖
# 浏览器打开 http://localhost:8080/
```

## 测试

```bash
go test ./...                  # Go 单元 + HTTP 层测试（9 个）
node --test test/e2e.test.mjs  # 端到端测试（8 个场景，自动编译并拉起服务）
```

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 表头树、目标字段、当前绑定、实时冲突报告、历史 |
| POST | `/api/mappings/preview` | 只预览：返回三类冲突与受影响字段，不改确认态 |
| POST | `/api/mappings/apply` | 批量应用；有冲突返回 409 并带原因与报告 |
| POST | `/api/headers/reorder` | 拖拽后按叶子身份的新顺序重排，绑定不改绑 |
| POST | `/api/mappings/undo` | 弹出快照，恢复原表头位置与映射 |
| GET | `/api/history` | 只读历史（响应含 `readOnly:true`，不接受变更动词） |
| GET | `/api/requests` | Go 接口桩记录：来源、入口ID、状态码、异常原因 |

请求通过 `X-Entry-Source` / `X-Entry-Id` 请求头标记入口来源（也支持 `source`、`entryId`
查询参数）。异常响应统一为 `{ "error", "reason", "source" }`，409 额外携带 `report`。

## 需求对照

- 多级表头映射 + 三类冲突分别展示：`internal/mapping/detect.go`，冲突台三个页签
  （重复目标 / 缺失字段 / 类型冲突），计数与列表分离。
- 接口桩记录请求来源，异常给出原因：`Store.RecordRequest` 与 `writeErr`，
  可在页面“Go 接口桩请求记录”或 `/api/requests` 查看。
- 拖动分组映射不错位、按字段身份更新：叶子用稳定 `id`，`ReorderLeaves` 只调整显示
  顺序；已确认绑定按身份保持，不随位置自动改绑（见 `TestReorderKeepsIdentitiesAndBindings`）。
- 批量应用前列出受影响字段：预览/409 均返回 `affectedFields`，应用按钮在有冲突时禁用。
- 撤销恢复原表头和映射：每次成功应用前压入快照（最多 10 个），`undo` 同时恢复树与绑定。
- 多入口并行、历史只读且操作继续：`Store` 用读写锁保护；`/api/history` 仅注册 GET，
  并行 e2e 用例验证三入口并发读历史/预览互不阻塞。
