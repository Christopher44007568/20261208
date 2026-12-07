# 审计证据关系画布

实现审计发现与证据之间的关系画布，支持「支持 / 反驳 / 待核实 / 已失效」四种关系，
覆盖证据版本化、两版本关系对比、跨入口冲突依据、待复核与测试端点回传等规则。

## 业务规则

- 关系类型：`support` 支持、`refute` 反驳、`pending` 待核实、`invalid` 已失效。
- 支持与反驳可同时存在，画布与对比统计中分别展示。
- 证据版本不可变；发布新版本**只影响关联的审计结论**，无关结论保持不变。
- 版本更新或测试回传后，已通过的关联结论退回「待复核」，**旧结论不能自动重新通过**，
  必须人工复核并显式通过；仍存在反驳/待核实关系时也不允许通过。
- 删除证据为软删除：关联关系标记「已失效」并进入待复核队列；恢复证据不会自动复活旧关系。
- 不同入口（画布 / 工作底稿 / 复核工作台 / 测试端点）修改同一关系时，
  必须提供「冲突依据」，否则返回 409；所有修改写入变更日志。
- 两版本关系对比为无状态计算，前端在对比期间保留当前选择。
- Go 测试端点 `POST /api/test/results` 回传带版本标记（`testRunId`、`tag`、`hash`）的结构化结果。

## 目录结构

```
main.go                     程序入口，内嵌 web 静态资源
internal/domain/model.go    领域模型与枚举
internal/store/store.go     线程安全内存存储 + 种子数据
internal/service/           业务规则（证据版本、关系、复核、对比、测试回传）
internal/httpapi/           HTTP 路由与错误码映射
web/                        前端画布（原生 HTML/CSS/JS，无构建依赖）
```

## 运行

```bash
go run .              # 默认监听 :8080
ADDR=:18080 go run .  # 自定义端口
```

打开 `http://localhost:8080` 使用画布。

## 测试

```bash
go test ./... -v
```

测试覆盖：版本更新只影响关联结论、旧结论不可自动通过、支持/反驳并存、
跨入口冲突依据、删除证据进入待复核、两版本对比无状态、测试端点回传及完整 HTTP 链路。

## 主要 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/canvas` | 画布全量快照（动态计算结论 Stale） |
| POST | `/api/evidence` | 创建证据（含 v1） |
| POST | `/api/evidence/{id}/versions` | 追加证据版本 |
| DELETE | `/api/evidence/{id}` | 软删除证据并进入待复核 |
| POST | `/api/evidence/{id}/restore` | 恢复证据 |
| GET | `/api/evidence/{id}/diff?from=1&to=2` | 两版本关系对比 |
| POST | `/api/relations` | 建立关系（支持/反驳可并存） |
| PUT | `/api/relations/{id}` | 修改关系（跨入口需冲突依据） |
| DELETE | `/api/relations/{id}` | 解除关系 |
| POST | `/api/findings/{id}/approve` | 人工通过结论 |
| POST | `/api/findings/{id}/reject` | 驳回结论 |
| POST | `/api/reviews/{id}/resolve` | 关闭待复核项 |
| POST | `/api/test/results` | Go 测试端点回传带版本标记结果 |
