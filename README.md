# CSP 违规回放器（CSP Violation Replayer）

一个完全本地运行的内容安全策略（Content Security Policy）违规事件回放工作台：
导入浏览器上报的 CSP 违规事件，按**页面 / 资源 / 指令**三个维度分组；修改策略后
**只重放受影响指令对应的事件**；每条历史判定都绑定当时的策略版本并只追加、不覆盖；
回放过程不发起任何真实外部请求，由 Go 内置的版本化测试端点提供响应版本标记与比较能力；
回放面板关闭后到达的回包一律丢弃，执行失败在界面上明确标红，绝不会画成成功。

## 需求与实现对应

| 需求 | 实现位置 |
| --- | --- |
| 导入本地违规事件 | `internal/model/event.go`（csp-report 信封 / 裸报告 / JSON 数组 / JSONL）、`POST /api/import`、`POST /api/import/file`、`web/app.js` 导入弹窗 |
| 按页面、资源、指令分组 | `internal/group/group.go`、`GET /api/state` 的 `groups`、前端三个分组页签 |
| 修改策略后只重放受影响规则 | `internal/csp/diff.go`（指令级差异）、`internal/replay/engine.go` 的 `affected` 范围与兜底链判定；`POST /api/policy` 返回 `affectedEventIds`，前端“只重放受影响规则” |
| 历史违规保留原策略版本、新结果不覆盖历史 | `internal/store`：策略版本不可变追加、回放 Run 仅追加；事件时间线 `GET /api/events/{id}`；报告 `original-policy` 快照匹配/留存 |
| 回放不触发真实外部请求 | CSP 匹配纯本地（`internal/csp`，无任何 HTTP 客户端）；探测端点 `GET /api/test/probe` 拒绝非 loopback/非夹具地址 |
| Go 测试端点标明响应版本并支持版本比较 | `internal/server/testendpoint.go`：`/api/test/version`（体 + `X-CSP-Test-Version` 头）、`/api/test/version/compare`；`internal/versioncmp`；前端“版本比较”弹窗 |
| 回放关闭后的回包必须被忽略 | `web/app.js` 的 `ReplaySession` token 守卫 + 轮询代数；关闭/取代即 `active=false`，迟到包计入 `ignoredPackets` 并丢弃；后端任务支持 cancel |
| 执行失败不得画成成功 | 抽屉严格按 run 状态渲染：`failed` 红色横幅 + `role="alert"` + 重试；网络/500 同样进入失败态；逐条 `error` 判定用紫色错误行与错误计数 |

## 目录结构

```
main.go                     # 入口：flag/环境变量、embed web 与样例、启动服务与基线回放
go.mod                      # 仅标准库依赖（Go 1.22+）
internal/
  csp/                      # CSP 解析、离线匹配、指令差异（无网络）
  model/                    # 违规事件模型与多格式导入解析
  group/                    # 页面/资源/指令分组键与聚合
  store/                    # 互斥存储、原子持久化、不可变策略版本与追加式 Run
  replay/                   # 回放引擎：all/affected/events/group 范围、取消、逐条隔离
  server/                   # HTTP 路由、JSON API、异步任务管理器、Go 测试端点
  versioncmp/               # 版本号数值段比较
web/                        # 零构建原生 HTML/CSS/JS 界面（go:embed 打包进二进制）
testdata/sample-csp-reports.json  # 16 条覆盖 3 个页面、7 类指令的本地样例
scripts/run-tests.sh       # gofmt + vet + 单元测试 + 构建 + API 冒烟
scripts/smoke.sh            # 临时端口启动并校验核心链路
e2e/ui-smoke.mjs            # 可选 Playwright 浏览器端到端（含关闭竞态/失败渲染）
```

## 快速开始

```bash
# 构建并运行（默认监听 127.0.0.1:18008，状态写入 ./data/store.json）
go run .
# 浏览器打开 http://127.0.0.1:18008

# 或编译后指定参数
go build -o cspreplay .
./cspreplay -addr 127.0.0.1:18008 -data data/store.json
# 可用环境变量：PORT（端口）、CSP_REPLAY_ADDR（完整地址）、CSP_REPLAY_DATA（状态文件）
```

首次启动会自动导入内置 16 条样例事件、建立 `policy-v1` 基线策略并生成一次全量基线回放，
因此打开页面即可看到分组与判定。`POST /api/reset` 或界面“重置示例数据”可恢复该初始状态。
状态文件为 `data/store.json`（已在 `.gitignore`）；删除它或用 `-data ""` 即纯内存运行。

## 推荐演示流程

1. 打开页面：默认“按页面”分组，可切换“按资源 / 按指令”，卡片显示事件数、判定构成与所用策略版本。
2. 点击任一卡片的“回放本组”，右侧回放抽屉展示逐条判定（已放行 / 仍拦截 / 待人工确认 / 回放错误）。
3. 在左侧策略编辑器中把 `script-src` 一行改为追加
   `https://tracker.example.org https://widgets.blog-cdn.example.net`，点击“保存策略并分析影响”：
   系统生成不可变的 `policy-v2`，差异仅 `script-src`，影响分析为 **4 个 script 类事件**。
4. 点击“只重放受影响规则（4 个事件）”：tracker 与评论脚本变为“已放行”，内联脚本与遗留 CDN 仍“仍拦截”；
   其他指令（style/img/connect/frame/worker/font）的事件不会被重放，卡片徽章仍显示 `policy-v1` 的历史判定。
5. 点击任意事件行打开详情：时间线保留 `policy-v1 仍拦截 → policy-v2 已放行` 的完整记录；
   其中 `legacy.shop.example.com` 事件携带报告自带的旧策略快照（`captured:pol-…`），同样可查看原文。
6. 打开右上角“版本比较”，选择 `test-endpoint-v1` 与 `test-endpoint-v3`，可看到 Go 测试端点给出的版本比较结果。
7. 在回放进行中点击右上角 × 或“停止并关闭”：抽屉关闭，服务端任务收到取消，迟到轮询回包被前端守卫丢弃
   （调试句柄 `window.__cspReplayDebug.lastClosed.ignoredPackets` 可观察丢弃数）。

## 验证

```bash
./scripts/run-tests.sh     # gofmt 检查 + go vet + go test ./... + go build + API 冒烟
./scripts/smoke.sh         # 单独运行 HTTP 链路冒烟（临时端口、临时数据目录）

# 可选：真实 Chromium 浏览器端到端（覆盖分组、增量回放、关闭竞态、失败渲染、导入、时间线）
node e2e/ui-smoke.mjs
# 若 playwright-core 装在其他位置：PLAYWRIGHT_CORE_PATH=/path/to/playwright-core node e2e/ui-smoke.mjs
# 也可用 PLAYWRIGHT_CHROMIUM_PATH 指定 chrome 可执行文件
```

Go 单测覆盖：CSP 解析/匹配/差异（`internal/csp/policy_test.go`）、多格式导入与稳定去重
（`internal/model/event_test.go`）、增量范围与历史不可变/取消（`internal/replay/engine_test.go`）、
HTTP 契约与异步取消（`internal/server/server_test.go`）、版本比较（`internal/versioncmp/version_test.go`）。
浏览器 e2e 共 30 项断言，已在本环境用 Playwright 1.65 + Chromium 1255 全部通过。

## HTTP API（JSON）

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/health` | 健康检查 |
| `GET /api/state` | 全量状态：事件、批次、策略版本谱系、Run 历史、三维分组、每个事件最新判定、测试端点版本 |
| `GET /api/groups?dimension=page\|resource\|directive` | 单维度分组 |
| `GET /api/events/{id}` | 事件详情 + 跨 Run 判定时间线 + 报告原始策略快照 |
| `POST /api/import` | 两种调用：信封 `{content, sourceName?, sample?}`（界面使用）；或直接提交原始 CSP 载荷（csp-report 信封 / 裸报告 / JSON 数组 / JSONL，curl 可直接 `--data @events.json`）；返回批次、新增/跳过数与最新 state |
| `POST /api/import/file` | `multipart/form-data`，字段 `file` 上传 `.json/.jsonl` |
| `GET /api/fixtures/sample-csp-reports.json` | 下载内置样例夹具 |
| `GET /api/policy/versions` | 不可变策略版本谱系与当前版本 |
| `POST /api/policy` | `{text, note?}` 校验并追加新版本；内容相同返回 `unchanged:true`；非法 CSP 返回 400 且当前版本不变；响应含 `changes`、`affectedCount`、`affectedEventIds`、可直接用于回放的 `replayRequest` |
| `GET /api/captured-policies/{hash}` | 某条报告 `original-policy` 的原始文本快照 |
| `POST /api/replay` | 同步回放，body 为 `replay.Request`，返回完整 Run |
| `POST /api/replay/runs` | 异步回放，返回 `{runId}`（202） |
| `GET /api/replay/runs/{id}` | 轮询任务：`running` 或终态 Run（`completed/failed/canceled`） |
| `POST /api/replay/runs/{id}/cancel` | 请求取消运行中的任务 |
| `GET /api/runs` / `GET /api/runs/{id}` | 追加式回放历史 |
| `POST /api/reset` | 恢复内置样例与基线回放 |
| `GET /api/test/version`（别名 `/test/version`） | Go 测试端点：`{version:"test-endpoint-v3", supportedVersions:[...]}`，响应头 `X-CSP-Test-Version` / `X-CSP-Test-Version-Number` |
| `GET /api/test/version/compare?a=&b=`（别名 `/test/version/compare`） | 数值段版本比较，返回 `compare:-1\|0\|1` 与中文 `relation/message` |
| `GET /api/test/probe?resource=`（别名 `/test/probe`） | 本地版本化资源探针；仅接受夹具名或 loopback URL，外部地址返回 403 |

回放请求体示例（策略变更后的增量回放）：

```json
{
  "trigger": "policy-change",
  "scope": { "kind": "affected" },
  "policyId": "policy-v2",
  "previousPolicyId": "policy-v1",
  "changedDirectives": ["script-src"]
}
```

`scope.kind` 还支持 `all`、`events`（`eventIds`）、`group`（`dimension` + `key`）。
可选 `stepDelayMs`（0–5000）用于本地测试制造可观测的竞态窗口。

## 关键设计说明

- **分组键**：页面按 `scheme://host+path`（忽略 query/fragment）；资源按 URL 来源 origin，
  `inline`/`eval`/`data:`/`blob:` 各有独立桶；指令取 `effective-directive`（缺失时从
  `violated-directive` 首 token 推断）。分组与组回放使用同一套键函数，保证“看到的组”就是“回放的范围”。
- **受影响规则**：先解析新旧策略并做指令级集合差异（忽略顺序与关键字大小写）。
  事件的生效指令按 CSP 兜底链解析（`worker-src/frame-src → child-src → default-src`），
  只要事件在旧版或新版下的生效键命中变化指令（含 `default-src` 兜底变化），即进入增量范围；
  未入选事件不产生新判定，界面继续展示其原策略版本下的最新结果。
- **历史不可覆盖**：策略文本每次保存都是新 `PolicyVersion`（`policy-vN`，内容哈希去重）；
  每次回放生成独立 `Run`（有序号、触发来源、范围、所用 `policyId/revision`、逐条 `Verdict`），
  Run 只追加并原子落盘（临时文件 + rename）。事件时间线按 Run 序号列出全部判定；
  导入时报告自带的 `original-policy` 会按哈希匹配谱系版本，匹配不上则存入 `capturedPolicies`
  快照并标记 `captured:pol-xxxxxxxxxxxx`。
- **关闭回包忽略**：前端每次 `startReplay` 生成会话 token；轮询响应处理前校验
  `activeSession === session && session.active`。关闭抽屉或用“重新回放/新回放”取代旧会话时，
  旧会话立即失活、清理定时器并 best-effort 调用 cancel；任何晚到的响应只增加
  `ignoredPackets` 计数，不写 DOM、不改状态。
- **失败语义分离**：执行状态（`running/completed/failed/canceled`）与策略判定
  （`allowed/blocked/indeterminate/error`）是两个维度。`blocked` 是回放成功得出的有效结论；
  任务失败、HTTP 5xx、网络不可达、持久化失败都会进入红色失败态并提供重试，
  绝不渲染绿色成功。单条事件评估 panic 也会被隔离为该条 `error` 判定。
- **无真实外部请求**：CSP 引擎只做字符串/URL 解析与来源匹配，整个回放链路没有任何出站 HTTP 调用；
  样例中的 `tracker.example.org`、`cdn.example.net` 等均为虚构主机，仅作为被评估的数据。
  唯一的“版本化响应”来自本进程的 Go 测试端点（loopback），探针守卫拒绝非本地目标。
- **零依赖前端**：`web/` 为原生 HTML/CSS/JS，无构建步骤、无 npm 依赖，通过 `go:embed`
  打包进单个二进制；Go 后端仅使用标准库。

## 边界与已知取舍

- 对仅含 `'nonce-*'/'sha256-*'` 的内联事件，CSP 报告只带截断样本，离线无法校验完整内容，
  引擎给出 `indeterminate`（待人工确认，琥珀色）而非猜测为放行或拦截。
- 主机源匹配覆盖 scheme、精确主机、`*.example.com` 通配、端口（含 `:*`）与路径前缀；
  不实现完整 CSP3 全部复杂语义（如 `'strict-dynamic'` 下的传递授权），遇到时按保守规则提示。
- 状态持久化为单机 JSON 文件，适合本地回放工作台；多用户/并发写入不在设计范围内
  （进程内互斥 + 原子替换保证单进程安全）。
