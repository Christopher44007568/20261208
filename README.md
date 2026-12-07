# 20261208

Repository initialized for 20261208.

## 字段差异审阅器 (fielddiff)

Go 编写的多来源字段差异审阅服务：按主键对齐不同版本来源，逐字段选择结果，
并保证失败重试下字段状态稳定。

### 核心语义

- **按主键对齐**：`review.Store.Diff` 跨来源按主键对齐记录，逐字段给出
  `identical / different / conflict` 状态；新增与删除同时出现时进入 `conflict`。
- **派生字段影响预览**：`PreviewImpact` 在用户选择一方前列出所有受影响的
  派生字段；`Decide` 返回受影响项，合并依赖字段前可提示。
- **撤销隔离**：`UndoDecision` 只撤销单个字段；已确认字段携带值快照，不受
  其他字段撤销影响。
- **事务化合并**：`Merge` 先暂存全部结果再整体写回，失败时不留半结果。
- **会话纪元**：`RestoreSession` 推进 epoch，旧会话回调被 `ErrStaleEpoch` 拒绝。
- **失败回执**：决策先处于 `pending`，只有成功回执才转为 `confirmed`；
  失败回执标记为 `failed`，绝不显示成功。回执与决策均幂等，可安全重试。
- **并发保护**：每次变更携带 `baseRevision`，并发改动中落后的一方收到
  `ErrStaleRevision`，必须重新加载。

### 运行与测试

```sh
go test ./...
go run ./cmd/fielddiff   # 监听 :8080，可用 FIELDDIFF_ADDR 覆盖
```

### HTTP API

- `GET  /api/diffs` — 当前字段差异（含 revision 与 epoch）
- `GET  /api/impact?pk=&field=&source=` — 选择一方前的派生字段影响预览
- `POST /api/decisions` — 逐字段选择 `{pk, field, source, baseRevision}`
- `POST /api/decisions/undo` — 撤销单个字段决策
- `POST /api/receipts` — 异步回执 `{Epoch, OpID, Success}`
- `POST /api/merge` — 事务化合并写回
- `POST /api/session/restore` — 恢复审阅界面（推进 epoch）
- `GET  /api/state` — 决策与合并结果快照
