# 文档安全打印编排器（Secure Print Orchestrator）

按页面类型隐藏敏感字段、控制分页并生成与可见页面同版本的打印清单；
打印预览不执行任何嵌入脚本，退出预览后屏幕布局、焦点与字段显示状态完整恢复。

## 运行

```bash
go run ./cmd/secureprint            # 默认 :8080
ADDR=:28080 go run ./cmd/secureprint # 端口占用时自定义
# 浏览器打开 http://127.0.0.1:<端口>/
```

## 测试

```bash
go test ./...          # 策略、分页、清单、并发冲突、恢复、HTTP 接口
node --test web/state.test.mjs  # 安全渲染与屏幕状态恢复
```

## 需求与实现对照

| 需求 | 实现位置 |
| --- | --- |
| 按页面类型隐藏敏感字段 | `internal/secureprint/policy.go`（全局键 + 页面类型键 + 请求级键，脱敏占位或直接移除） |
| 控制分页 | `internal/secureprint/orchestrator.go` 的 `paginate`（每页字段上限，页号确定性） |
| 打印清单 | `buildManifest`：逐页列出可见字段数与隐藏键，与分页共用同一 `Version` |
| Go 样例接口空结果 + 明确状态 | `doc-empty` 样例与统一信封 `Envelope`，返回 `"status":"EMPTY"`（另有 `OK/CONFLICT/INVALID`） |
| 预览不执行嵌入脚本 | 服务端 `sanitize.go` 清除 `script`/事件属性/`javascript:`/CSS 表达式；客户端 `web/state.js` 仅用 `textContent` 文本节点渲染，双重防护 |
| 退出恢复屏幕布局、焦点、字段状态 | `web/state.js` 的 `captureScreenState`/`restoreScreenState`（滚动位置、焦点标识、屏幕快照） |
| 分页与摘要同一版本 | 内容哈希 `contentVersion` 同时写入快照与清单，`manifest.version == snapshot.version` |
| 并发修改保护 | 修订号校验 `Snapshot.Verify`，打印前调用 `/api/print/{version}/verify`，冲突返回 409 `CONFLICT`，需重新筛选 |
| 筛选后完整数据可恢复 | 快照保留完整 `Document`（`/api/restore`），打印载荷 `PublicView` 不携带任何原始敏感值 |

## HTTP 接口

- `POST /api/orchestrate`：应用策略 → 脱敏 → 净化 → 分页 → 清单，返回版本化预览数据。
- `POST /api/print/{version}/verify`：打印前校验文档修订号，未变更返回 `OK`，并发修改返回 409 `CONFLICT`。
- `POST /api/restore`：按快照版本返回完整未筛选文档，用于屏幕数据恢复。
- `GET  /api/document?documentId=`：屏幕视图的完整数据（不进入打印载荷）。
- `POST /api/dev/bump?documentId=`：模拟其他用户并发修改（演示用）。

## 目录

```
cmd/secureprint/main.go          服务入口（ADDR 环境变量配置端口）
internal/secureprint/
  model.go        数据模型与快照结构
  policy.go       页面类型字段策略
  sanitize.go     嵌入脚本净化
  orchestrator.go 版本、分页、清单、并发校验
  store.go        并发安全的内存仓储
  handler.go      统一状态信封的 HTTP 接口
  sample.go       含恶意脚本与空文档的样例数据
  *_test.go       单元与 HTTP 集成测试
web/              打印预览前端（ES module + 文本节点安全渲染）
```
