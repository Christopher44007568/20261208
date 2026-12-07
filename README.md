# 20261208

Repository initialized for 20261208.

## 数据关系注释画布

节点/连线画布 + 本地 Go API，支持批注（评论、状态、证据引用）、失效区、
失败重试与任务回放。

### 运行

```sh
go run .            # 默认 http://127.0.0.1:8080
ADDR=127.0.0.1:9000 DATA=data/store.json go run .
```

打开浏览器访问对应地址即可使用画布。

### 设计要点

- 批注按稳定对象身份（`targetType` + `targetId`）保存，与节点位置、连线端点无关；
  改接连线不会复制其他连线的批注来源。
- 删除对象只把其批注标记为 `orphaned` 进入失效区，底层数据保留；
  筛选仅在前端隐藏对象，从不下发删除。
- 每次执行数据关系注释需持有效任务身份；页面恢复可见后旧身份作废，
  服务端对过期身份返回 `409`，客户端自动换新重试。
- 失败操作记录在任务日志中，可通过 `POST /api/tasks/{id}/retry` 重试，
  `POST /api/replay` 可从任务日志整体回放重建批注状态。
- 导入旧数据时按 `datasetId` 核对原归属，归属不符的记录进入隔离区而非恢复。

### API 摘要

- `POST /api/identity` 签发新任务身份（作废旧身份）
- `POST /api/tasks` 提交批注任务（含操作列表）
- `POST /api/tasks/{id}/retry` 重试失败操作
- `GET /api/annotations` 列出批注（含失效区与隔离区）
- `POST /api/graph/sync` 同步存活对象集合（仅真实删除时调用）
- `POST /api/replay` 回放任务日志
- `POST /api/import` 导入旧数据（含归属核对）
