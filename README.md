# 下载链接意图确认器（Download Link Intent Confirmer）

在用户触发下载前弹出意图确认框，展示**最终域名、文件类型、预计大小、链接来源链**，
并允许在**一次会话内记住**选择。后端为纯 Go 标准库实现：内置 Go 编写的 Mock API
（记录每个请求的来源，异常返回中文原因）、版本化确认聚合、会话授权存储与幂等任务管理，
前端为无构建步骤的原生 HTML/CSS/JS。

## 核心安全不变量

- 会话授权绑定属性指纹 `SHA-256(规范化 域名 | MIME 类型 | 字节大小 | 有序来源链)`；
  域名/类型/大小/来源链任一变化，指纹改变，旧授权自动失效并记录原因。
- 确认与恢复携带版本号 `revision`，服务端做乐观并发校验；版本不一致返回 `409 VERSION_CONFLICT`，
  响应同时给出新旧两个版本的属性与指纹，**服务端不替调用方选版本**，界面展示两版本对比并要求用户显式选择。
- 取消时**先调用 Mock API 释放临时下载地址**，成功后才把意图置为 `canceled`；已释放地址再访问返回
  `410 TEMP_ADDRESS_UNAVAILABLE` 与释放原因，界面与服务端都不留可用临时入口。
- 同一意图的确认按「意图 ID + 幂等键」去重；重复点击/并发确认只创建一个下载任务
  （`internal/app/flow_test.go` 用 24 个并发确认、`internal/intent/tasks_test.go` 用 32 个并发 Start 验证，`go test -race` 通过）。
- 链接过滤切换不销毁待确认意图；「稍后处理」保留意图与临时地址，列表上方出现「恢复确认」条，
  经 `GET /api/intents/{id}` 取回当前版本继续。

## 运行

```bash
# 组合服务：Mock API + 确认器 API + Web 界面（默认 127.0.0.1:8080）
go run ./cmd/server -addr 127.0.0.1:8080 -web web
# 也可用 PORT=18080 go run ./cmd/server
# 浏览器打开 http://127.0.0.1:8080/
```

仅运行独立的 Go Mock API（供其他前端/检查器对接）：

```bash
go run ./cmd/mockapi -addr 127.0.0.1:8090
```

## 测试与冒烟

```bash
go test ./... -count=1   # 领域不变量、Mock HTTP、端到端流程（含并发/冲突/取消释放/会话记忆）
go test -race ./...      # 竞态检测
bash scripts/smoke.sh    # 构建二进制 + curl 完整 8 步流程，自动选择空闲端口
```

浏览器级验证已用 Playwright + Chromium 跑通 29 项检查：四要素展示、记住授权横幅、
过滤切换后恢复、取消释放、并发冲突双版本面板与显式选择、异常原因面板、来源记录与审计。

## 目录

```
cmd/server/main.go        组合入口：挂载全部路由与 web/，loopback 基址注入确认器
cmd/mockapi/main.go       独立 Go Mock API 入口
internal/intent/          快照/来源链/指纹、会话授权、版本化意图注册表、幂等任务管理器
internal/mockapi/         Go Mock API：固定目录、临时令牌、来源请求日志、故障/来源变化场景、HTTP 客户端
internal/app/             确认器编排与 HTTP API、下载流式代理、审计日志、静态托管
web/                      index.html + styles.css + js/{api,confirmer,panels,app}.js
scripts/smoke.sh          端到端 curl 冒烟
```

## HTTP API

会话标识：`dic_session` 会话 Cookie（无 Expires，浏览器关闭即清除）或请求头 `X-Session-Id`。

### Go Mock API（`/mockapi`，记录请求来源）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/mockapi/health` | 健康检查 |
| GET | `/mockapi/links` | 固定链接目录（含分类与快照） |
| GET | `/mockapi/links/{id}/meta` | 当前最终元数据：最终域名、MIME/类型、大小、来源链、版本；响应带 `X-Mock-Revision` |
| POST | `/mockapi/downloads/tokens` | 入参 `{linkId,revision}`，签发绑定版本的临时下载地址；旧版本返回 409 |
| POST | `/mockapi/tokens/{id}/release` | 释放临时地址（幂等），取消/换版/来源变化时调用 |
| GET | `/mockapi/t/{token}` | 临时地址内容流（正确 Content-Type/Length/Disposition）；释放或过期返回 410 |
| GET | `/mockapi/requests` | 来源请求记录（来源头、Referer、转发的页面 Referer、UA、状态码、链接 ID） |
| GET/POST | `/mockapi/scenario` | 场景 `ok`/`fail-meta`/`fail-token`/`source-changed`/`latency`，可带 `targetLinkId`、`latencyMs` |
| POST | `/mockapi/scenario/reset` | 恢复正常 |

Mock 错误统一为 `{"error":{"code","message","reason","details"}}`，`reason` 是可读中文原因。
每个请求（含确认器后端经真实 loopback HTTP 发出的调用）都带 `X-Request-Source` 并被记录，
例如 `confirmer:prepare`、`confirmer:confirm-recheck`、`confirmer:cancel`、`web-console`。

### 确认器 API（`/api`）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/session` | 获取/建立会话 ID |
| GET | `/api/links?filter=all\|archive\|document\|image\|data` | 过滤后的链接列表与过滤项 |
| POST | `/api/intents/prepare` | `{linkId}`：拉元数据、签发临时地址、创建/复用开放意图，返回确认框全部数据与 `remembered` 授权 |
| GET | `/api/intents` | 当前会话全部意图（恢复条使用） |
| GET | `/api/intents/{id}` | 取意图当前版本（过滤变化后恢复） |
| POST | `/api/intents/{id}/refresh` | 重拉最新来源、换发临时地址（释放旧的）、追加新版本、失效不匹配授权 |
| POST | `/api/intents/{id}/concurrent-bump` | 演练：模拟另一客户端提交来源新版本 |
| POST | `/api/intents/{id}/confirm` | `{revision,remember,idempotencyKey}`：版本校验→来源复核→授权绑定→幂等建任务；冲突 409 |
| POST | `/api/intents/{id}/cancel` | `{reason}`：释放临时地址并取消意图（幂等） |
| GET | `/api/tasks`、`/api/tasks/{id}` | 下载任务列表/详情 |
| GET | `/api/tasks/{id}/download` | 经确认器代理流式取回 Mock 文件，任务状态 created→downloading→completed/failed |
| GET | `/api/grants` | 会话授权及其有效/失效状态与原因 |
| GET | `/api/audit` | 审计事件（准备、记忆、冲突、来源变化、失效、取消释放、建任务、去重） |

## 需求对照

| 需求 | 实现位置 | 自动化验证 |
| --- | --- | --- |
| 触发下载前展示域名/类型/大小/来源 | `web/index.html`、`web/js/confirmer.js`、`internal/intent/model.go` | `internal/app/flow_test.go`、Playwright 对话框断言 |
| 一次会话内记住选择 | `internal/intent/grants.go`、`POST /confirm {remember}`、`PrepareResult.remembered` | `TestEndToEndRememberConfirmDedupAndDownload` |
| 授权绑定四属性 | `Snapshot.Binding/Fingerprint`（SHA-256 规范化元组） | `internal/intent/model_test.go` 逐属性敏感性 |
| Go Mock API 记录请求来源 | `internal/mockapi/serve.go#sourceRecorder`、`RequestRecord`、`GET /mockapi/requests` | `internal/mockapi/handler_test.go`、smoke 第 8 步 |
| 异常时给出原因 | `intent.AppError` 错误信封与中文 `reason`；`fail-meta/fail-token` 场景 | `TestMockErrorScenarioReturnsReason`、UI 错误面板检查 |
| 来源变化后旧授权失效 | `GrantStore.InvalidateLinkGrants`、确认时指纹复核返回 `SOURCE_CHANGED` | `TestEndToEndSourceChangeInvalidatesOldGrantAndReleasesTemp` |
| 取消释放临时地址、不留入口 | `Service.Cancel` 先 release 后 MarkState；释放后令牌返回 410 | `TestEndToEndCancelReleasesTempAddress`、smoke 第 6 步 |
| 重复点击不生成两个任务 | `TaskManager.Start` 按意图+幂等键去重；前端按钮禁用与在途守卫 | 24 并发确认、32 并发 Start、重复确认返回同一任务 |
| 过滤变化后恢复确认 | 过滤 tab 纯前端；「稍后处理」+ 恢复条 + `GET /api/intents/{id}` | Playwright 过滤切换→恢复检查 |
| 并发冲突不悄悄选版本 | `Registry.CheckRevision` + `RevisionConflict` 双版本；409 冲突面板需显式选择 | `TestRegistryRevisionConflictDoesNotPickVersion`、`TestEndToEndConcurrentRevisionConflictRequiresExplicitChoice`、UI 冲突检查 |

## 页面演练路径

1. 按类型过滤链接，点「下载」打开确认框，核对四要素与来源链。
2. 勾选「本次会话记住…」后确认：浏览器开始下载，任务列表出现 1 个任务，授权列表出现有效授权。
3. 再次点同一链接：确认框显示绿色「已记住」横幅；可点「稍后处理」→ 切换过滤 →「恢复确认」。
4. 框内点「制造并发版本冲突」→ 点「确认下载」：出现双版本冲突面板，显式选择「使用最新版本重新确认」后才继续。
5. 点「模拟来源变化」后确认：返回 `SOURCE_CHANGED`，旧授权在授权面板标记失效及原因，旧临时地址 410。
6. 点「注入异常原因」后确认：错误面板展示 Mock 返回的中文原因；顶栏「恢复 Mock 正常」复位。
7. 任意确认框点「取消」：临时地址立即释放；右侧任务/授权/来源记录/审计面板可观察全过程。

本项目仅使用 Go 标准库与原生前端，无第三方 Go 依赖、无前端构建步骤。
