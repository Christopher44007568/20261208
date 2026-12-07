# 事件监听归属审计本地服务（Go）

接收浏览器侧审计器上报的约定字段，按 `attributionKey` 去重持久化，
并维护可恢复队列。服务只写自身快照文件，不影响仓库已有草稿。

## 运行

```bash
go run .
# 可选环境变量
AUDIT_LISTEN_ADDR=127.0.0.1:8787
AUDIT_SNAPSHOT_PATH=data/audit-snapshot.json
```

## 接口

- `GET /healthz`：健康检查与 schema 版本。
- `POST /ingest`：上报诊断信封；同键 upsert，重复重跑不累计。
  缺必填字段返回 `422` 并入 invalid 队列，畸形 JSON 返回 `400`。
- `GET /diagnostics?status=&taskId=`：过滤查询。
- `GET /recoverable?kind=recoverable|invalid|stale`：队列状态与明细。
- `POST /enqueue`：暂存依赖未满足的记录。
- `GET /snapshot`：全量约定字段快照。

## 测试

```bash
go test ./... -count=1
go vet ./...
gofmt -l .
```

覆盖 upsert 去重、缺字段拒绝且不伪造、可恢复/stale 队列隔离、
快照持久化往返与 HTTP 行为。
