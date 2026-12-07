# 20261208

Repository initialized for 20261208.

## 物料流程分支编辑器

节点记录输入、产出、损耗与可替代料；分支变更只重算受影响库存与产出，
已完成处理记录不可删除；替代料替换进入新版本，旧路径可查看，回滚恢复
库存计算且保留全部历史。

### 运行

```bash
go run ./cmd/server -addr :8080 -seed 42
# 打开 http://localhost:8080
```

### 测试

```bash
go test ./...
```

### Mock API（固定种子，边界数据可重复）

- `GET /api/flows` / `GET /api/flows/{id}?version=N` — 流程与历史版本（只读）
- `GET /api/flows/{id}/inventory` — 当前版本库存计算
- `POST /api/flows/{id}/substitute` — 替换可替代料 `{nodeId, altIndex}`，生成新版本并局部重算
- `POST /api/flows/{id}/rollback` — 回滚 `{version}`，恢复库存计算，不删历史
- `POST /api/flows/{id}/branch` — 分支处理，`source`/`version`/`failedNode` 缺一不可
- `GET /api/records` — 已完成记录；`DELETE /api/records/{id}` 恒返回 405
- `POST /api/mock/seed?seed=42` — 重置边界数据（零损耗、零净产出、零比例替代料、超大数量等）
