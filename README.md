# 20261208

Repository initialized for 20261208.

# 数据快照比较器（Snapshot Comparator）

本地数据快照的字段级比较工具：按稳定实体 ID 对齐多个快照，区分新增、删除、
移动和值变化；切换基准快照时差异索引与选择位置同步更新，重排不会被误判为
“全部删除后重写”。

## 运行

```bash
go run ./cmd/snapshot-server -addr 127.0.0.1:8080 -data ./data
# 浏览器打开 http://127.0.0.1:8080
```

快照以独立 JSON 文件保存在 `-data` 目录，写入采用临时文件 + 原子重命名。

## 测试

```bash
go test ./...                  # diff 引擎、存储、HTTP 处理器
node --test web/diff-index.test.js   # 基准切换选择锚定等前端纯逻辑
./scripts/e2e.sh               # 起真实服务的端到端冒烟测试
```

## 设计要点

- 稳定实体对齐：`internal/snapshot/diff.go` 用实体 `id` 建索引，位置变化记为
  `moved`，字段值差异记为 `changed`，两类计数独立，同一实体可同时命中两者。
- 字段级差异：对齐实体取字段名并集，仅输出值不同的字段，包含基准值与对照值。
- 基准切换：前端 `web/diff-index.js` 在新 diff 上按 ID 重建索引并重新定位选择；
  实体消失时清空选择而不是跳到其他记录。
- 响应版本：每个成功响应带 `X-Response-Version`（响应体哈希），快照接口另带
  `X-Snapshot-Version`（快照内容哈希），diff 接口同时返回基准与对照两个版本。
  页面从后台返回时重新拉取并比对版本，版本变化或请求失败时进入可解释的错误态。
- 损坏快照：解析失败返回 `422` 且 `corrupt: true`，不会静默修复或覆盖；列表仍
  展示损坏项，只能显式删除，数据本身不可恢复。
- 关闭比较：仅重置比较视图，工作数据保存在 `localStorage`，不受比较开关影响。

## HTTP 接口

- `GET /api/snapshots`：快照列表（含损坏标记）
- `POST /api/snapshots`：创建快照，响应头带 `X-Snapshot-Version`
- `GET /api/snapshots/{name}` / `DELETE /api/snapshots/{name}`
- `GET /api/diff?base=A&head=B`：比较两个已保存快照
- `POST /api/diff`：请求体 `{base, entities}`，比较基准快照与未保存的工作数据
