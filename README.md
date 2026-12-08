# 跨 iframe 剪贴板协商器

一个可本地运行的跨 iframe 剪贴板权限协商与数据传递演示：插件 iframe 不能直接绕过宿主访问剪贴板，只能通过带协议版本和来源校验的 `postMessage` 向宿主请求复制或读取指定格式；宿主弹窗明确展示请求来源、目标区域、方向、格式集合、请求身份和载荷预览。Go 后端进程负责请求解析、身份绑定、可注入失败的重试、取消和并发隔离；浏览器内核负责同意队列、同类拒绝抑制、插件销毁撤销、迟到结果隔离和草稿保护。

## 快速运行

```bash
go run . -addr 127.0.0.1:18090
# 打开 http://127.0.0.1:18090
```

默认场景为 `fail-once`：每个新请求的第一次 Go 数据源调用返回可重试故障，后端用同一 `requestId` 退避重试，第二次成功。页面右上角可切换 `ok`、`fail-once`、`fail-times`、`fail-always`、`timeout`、`permanent`、`concurrency` 并应用。

其他参数：

```bash
go run . -addr 127.0.0.1:18090 \
  -concurrency 16 \
  -max-attempts 3 \
  -retry-base 20ms \
  -retry-max 250ms \
  -scenario fail-once
```

## 验证

```bash
go test -race ./...
npm run test:js
npm run check:js
npm run e2e
```

`npm run e2e` 会自动构建 Go 服务、启动独立端口和本机 Chromium（可用 `CHROME_BIN` 指定浏览器；端口冲突时用 `E2E_PORT=18193 E2E_CDP_PORT=18194 npm run e2e` 覆盖），真实加载宿主页与三个 iframe，并验证拒绝抑制、确认后重试、目标暂存插入、销毁撤销、宿主重建、可见性草稿保留和 8 路并发。

## 目录

- `main.go`：Go HTTP 服务入口、信号优雅关闭、参数与场景配置。
- `internal/negotiation`：请求身份、格式归一化、内存注册表、状态机、重试循环、取消、幂等和脚本化剪贴板数据源。
- `internal/api`：HTTP JSON API、安全响应头、请求体限制、错误码映射和嵌入式静态资源。
- `web/embed.go`：用 `go:embed` 打包 `web/static`。
- `web/static/index.html`：宿主页面、同意弹窗、故障控制、草稿区和台账。
- `web/static/frames/plugin.html`：三个嵌入区域共用的插件页面。
- `web/static/js/negotiator-core.js`：与 DOM 解耦的协商内核和 Node 可测状态机。
- `web/static/js/protocol.js`：消息类型、格式归一化、同类键和转义工具。
- `web/static/js/policy.js`：当前宿主会话内的同类拒绝记忆。
- `web/static/js/host-app.js`：宿主消息接线、DOM 渲染调度、生命周期、轮询和可见性保护。
- `web/static/js/plugin-client.js`：iframe 插件握手、严格父子消息校验和请求发送。
- `web/static/js/clipboard-broker.js`：确认成功后的系统剪贴板写入或目标 iframe 投递。
- `web/static/js/plugin-workspace.js` / `safe-html.js`：确认数据暂存、光标插入和 HTML 白名单清洗。
- `scripts/e2e-smoke.mjs`：零第三方依赖的 Chromium CDP 端到端冒烟。

## 需求对照

| 需求 | 实现位置与行为 |
| --- | --- |
| 插件只能通过宿主请求复制/读取特定格式 | iframe 内 `PluginClient` 只通过 `window.parent.postMessage` 发送 `plugin:request`；宿主校验 `event.origin === location.origin`、`event.source` 已注册窗口和消息来源标记。 |
| 显示请求来源与目标区域 | 同意弹窗用来源/目标双节点展示区域名称、区域 ID、插件实例、方向、格式集合、完整 `requestId`、同类键和载荷预览；台账卡片同样保留来源→目标。 |
| 请求绑定来源、目标格式和请求身份 | Go `CreateInput` 校验并保存 `requestId + hostSessionId + pluginInstanceId + Source + Target + Direction + sorted Formats`；同一 ID 的不同绑定返回 `identity_conflict`。前端 `policyKey` 使用来源、目标、方向和排序格式集合。 |
| 用户拒绝后同类请求不再弹窗 | `RejectionPolicy` 在当前宿主内存中记录同类键；后续同类请求直接生成 `denied/same-class-rejected` 结果并通知插件，不进入同意队列。页面提供“清除”和“重建宿主”重新询问。 |
| 插件销毁撤销未完成请求 | 宿主区域按钮、插件“销毁本插件”消息、`pagehide` 和 `MutationObserver` 移除 iframe 都会调用 `core.destroyPlugin`；该区域作为来源或目标的所有未完成请求调用 Go `cancel`，每个请求有独立 context 和取消函数。 |
| 宿主重建不继承旧授权 | 拒绝策略、请求表、插件注册表和 `hostSessionId` 全部只存在于页面内存；没有 `localStorage`/cookie 授权。`location.reload()` 后生成新宿主会话，E2E 断言拒绝数和请求数归零。 |
| 数据只在确认后传递 | `POST /api/negotiations` 只登记元数据；用户点击允许后宿主才调用 `/execute` 并提交复制项。Go 成功后宿主才写系统剪贴板或向目标帧发送 `host:delivery`；目标帧先进入暂存区，由用户选择插入光标或追加。 |
| Go 处理失败重试与并发隔离 | `Manager.run` 对每个请求使用独立 mutex、context、状态和退避循环；`ScriptedProvider` 按 `requestId` 隔离故障计数，全局信号量限制并发。失败重试和手动重试都复用原 `requestId`，成功后重复调用返回同一结果。 |
| 快速切换目标时成败分开、重试不重复 | 台账按全部/待处理进行中/成功/失败拒绝分类；每张卡片按请求 ID 独立渲染；失败卡片的“同身份重试”只调用该 ID 的 `/retry`，并发重复执行由状态机和互斥保护。 |
| 后台返回后远端结果不冲掉未提交内容 | 宿主轮询只更新台账；`composerDraft` 的值、选区和焦点在 `visibilitychange` 后恢复。目标编辑器不被远端结果直接写入，确认数据进入 inbox；插件帧也保存并恢复编辑器选区。 |
| Go 只承接请求解析，不管理界面状态 | Go 保存协商记录、重试和审计事件；不保存 DOM 草稿、焦点、弹窗选择或过滤标签。UI 状态全部在浏览器内核与视图层。 |

## HTTP API

所有 JSON 接口均返回 `{ "ok": true, ... }` 或 `{ "ok": false, "error": { "code", "message" } }`。

- `GET /api/health`、`GET /api/version`
- `POST /api/negotiations`：创建绑定身份的请求记录，请求体为 `CreateInput`。
- `GET /api/negotiations?hostSessionId=...`：列出请求快照。
- `GET /api/negotiations/{id}`：获取状态、尝试次数、结果、失败和事件。
- `POST /api/negotiations/{id}/execute`：用户确认后执行；复制请求体为 `{ "items": [{"format":"text/plain","data":"..."}] }`，读取可为空。
- `POST /api/negotiations/{id}/deny`：记录用户拒绝或同类策略拒绝。
- `POST /api/negotiations/{id}/cancel`：撤销未完成请求。
- `POST /api/negotiations/{id}/retry`：失败后用同一请求身份重跑。
- `GET/POST /api/scenario`：读取或设置 `ok|fail-once|fail-times|fail-always|timeout|permanent|concurrency` 与延迟。
- `POST /api/reset`：清空后端请求和故障计数。

## 推荐演示路径

1. 打开首页，等待三个 iframe 显示“已连接”，右上角 Go 状态为 `ok`。
2. 在“报表来源插件”选择目标“目标富文本编辑区”和 `text/plain`，点击“通过宿主发起请求”。
3. 核对弹窗中的来源 `报表来源插件`、目标 `目标富文本编辑区`、格式和请求 ID，点击“拒绝，同类不再弹窗”。
4. 在来源插件点击“自动再发同类请求”：宿主不再弹窗，台账出现策略抑制记录，插件日志说明被拒绝策略拦截。
5. 点击右侧“清除”拒绝记忆；在来源插件重新发起并点击“允许并传递”。默认 `fail-once` 场景下台账会显示一次 `provider_failure`、退避后 `request_succeeded` 和相同 `attempts` 身份。
6. 目标编辑区出现“已确认数据暂存”；点击“插入光标处”，验证原草稿仍在且载荷被安全插入。
7. 在表格区域发起一个读取请求但不确认，点击宿主区域卡片上的“销毁”；对应请求变为 `canceled`，iframe 被移除。
8. 点击右上角“重建宿主”：页面刷新后三个区域重新握手，旧拒绝记忆和请求台账不继承。
9. 在宿主草稿区输入并选择文字，切换浏览器标签或模拟 `visibilitychange` 后返回，草稿与选区保持。
10. 点击“并发 8 请求”，在弹窗队列中连续允许；8 个请求独立成功，后端场景并发计数和 Go `-race` 测试可用于核对隔离。

## 安全与边界说明

- 所有页面和 iframe 由同一个 Go 进程以同源方式提供；`postMessage` 同时校验 origin、`event.source` 和消息信封来源，不使用 `'*'`。
- HTML 剪贴板内容在插入 `contenteditable` 前经过白名单清洗，移除 `script`、事件属性、`style`、`src` 和危险 URL；纯文本与 JSON 始终以文本节点或转义预览呈现。
- 系统剪贴板写入使用 Async Clipboard API，失败时尝试传统复制回退；即使浏览器拒绝系统剪贴板，Go 协商回执和 iframe 间确认投递仍保留在台账与暂存区。
- 拒绝记忆是会话内负向策略，不是跨宿主持久授权；当前实现刻意不持久化任何同意或拒绝状态。
