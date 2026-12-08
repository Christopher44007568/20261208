# 分面结果探索器（Facet Result Explorer）

一个由 **Go 标准库请求代理** 驱动的分面结果探索器：代理从同一份不可变快照
计算“当前结果 + 每个分面选项的命中数 + 不可用原因 + 来源”，下发**可直接渲染的
JSON 载荷**；前端是无构建步骤的原生 HTML/CSS/ES Module 薄层，只负责渲染与交互。
异常（参数错误、未知快照、模拟上游故障）一律返回带中文原因、错误码、来源与
请求编号的结构化错误体，界面展示原因而不是空白或假结果。

## 核心语义（与需求逐条对应）

- **命中数与包含 / 排除 / 组合条件**：6 个分面（数据领域、数据格式、许可协议、
  覆盖区域、更新频率、开放状态）共 31 个选项、26 条带稳定身份 `ds-001…ds-026`
  的记录。每个选项显示当前快照下的命中数；每个选项提供「包含」「排除」两个开关，
  同维度多值为 OR，跨维度为 AND，排除值硬过滤；条件以 chip 形式展示模式与标签。
- **不可用选项解释原因而不消失**：任何命中数为 0 的选项仍完整保留在分面列表中
  （虚线琥珀卡片），行内展示明确原因与结构化阻断条件列表；上游声明的跳过项
  （`domain=energy` 403、`license=restricted` 法务未审）以紫色卡片保留，
  携带 `skipReason` 与 `source`。
- **原因归因到具体其他条件**：对零命中选项，引擎做反事实分析——逐个移除当前
  其他分面的条件，若移除某条件后能恢复候选，则它是直接阻断项，给出
  “移除条件「包含 数据领域「气象监测」」后可恢复 2 条候选记录”及该条件来源；
  单个条件都不够时枚举最小联合移除集，给出“需要同时移除 A、B”的组合原因。
  分面计数采用标准“放松本分面自身条件”口径，因此选择某值不会把同维度兄弟选项
  计数清零，只有**其他条件**能让选项不可用。
- **清空全部恢复原始顺序**：结果始终按快照稳定秩 `Record.Rank`（即稳定记录身份
  顺序）过滤输出，前端永不重排。任意筛选 / 组合 / 检查点往返后清空条件，
  `resultOrder` 与初始 `ds-001 … ds-026` 完全一致（有 Go 与 Playwright 断言）。
- **清空一项只恢复相关候选**：移除单个 chip 只删除该条件并整体重算。例如
  `交通出行 + 实时 + 华南` 下 `格式=在线 API` 被「华南」阻断（移除恢复 2 条）；
  仅移除「华南」后，`在线 API` 立即恢复为 2 条，而 `覆盖区域=华南` 仍因
  `交通出行 + 实时` 组合不可用并给出更新后的原因；其余条件与 chip 不受影响。
- **选中的隐藏 / 跳过值仍可移除**：已选条件（含计数为 0、被阻断或上游跳过的
  值）永远生成带 `×` 的 chip，跳过值 chip 带「已跳过」标记；chip 栏是权威
  移除入口，与选项行是否禁用 / 折叠无关。
- **计数与结果同一快照**：`Explore(snapshot, conditions)` 在单次调用内从同一个
  不可变 `Snapshot` 派生 `records`、`resultOrder` 与全部分面计数；响应回显
  `snapshot.id` 与 SHA-256 摘要 `digest`。代理进程内快照不可变，并发请求共享
  只读快照（`go test -race` 覆盖 32 并发）。
- **历史检查点与跳过项溯源**：前端 `CheckpointHistory` 为每次成功状态记录检查点
  （序号、时间、条件集、结果数、快照摘要），相同条件签名去重；点击检查点恢复
  条件并重新请求确定性载荷。返回任一检查点后，「跳过 / 不可用原因与来源」抽屉
  仍列出全部跳过项与不可用项的原因、来源 feed、阻断链，并可“定位到分面选项”。
- **Go 请求代理下发可直接渲染模拟载荷、异常给原因**：`internal/proxy` 是纯标准库
  本地代理（只监听回环，不构造任何出站 HTTP 客户端，有源码扫描测试守护）。
  `GET/POST /api/explore` 返回扁平的渲染视图模型（`snapshot/facets/records/
  activeChips/skipAudit/resultOrder` + `requestId/sequence/generatedAtUtc`），
  浏览器直接渲染。`?fault=upstream|timeout|badpayload` 注入模拟上游异常，分别返回
  502/504/502 与中文原因、`code`、`source`、`retryable`、请求编号；界面红色
  异常条展示原因并提供重试 / 切回正常代理。

## 目录结构

```
cmd/facetproxy/main.go          代理入口：-addr / -web，或 FACET_ADDR 环境变量
internal/facet/
  model.go                       领域类型、条件、来源、错误与标签索引
  mock.go                        不可变快照构造与 SHA-256 摘要
  mock_facets.go                 6 个分面、选项与来源、2 个上游跳过项
  mock_records.go                26 条确定性记录（内置阻断/组合场景）
  engine.go                      校验、稳定过滤、分面计数、载荷装配
  explain.go                     单条件/联合阻断反事实归因
  payload.go                    可直接渲染的视图模型 DTO
  engine_test.go                领域不变量与全部关键场景测试（含 -race 并发）
internal/proxy/
  proxy.go                       Proxy、路由、响应/错误信封、请求元数据
  codec.go                       c=facet.value.mode 条件编解码
  handlers_explore.go            GET/POST 解析、故障注入、错误映射
  proxy_test.go / static_test.go HTTP 契约、异常原因、静态资源、无出站客户端、并发
web/
  index.html                     三栏布局 + 条件栏 + 审计抽屉 + 异常条
  styles.css                     响应式样式（桌面三栏 / 平板两栏 / 手机单栏）
  js/api.js                      代理客户端与 ProxyError
  js/history.js                  纯函数检查点状态机（Node 可测）
  js/render.js                   纯 HTML 渲染层（转义、原因、来源、检查点/审计）
  js/app.js                      控制器：状态、事件委托、抽屉、故障恢复
tests/explorer.test.mjs         Node 测试：检查点、URL 编码、渲染契约与转义
scripts/smoke.sh                构建 + 起服务 + 33 项 curl 契约检查
scripts/browser-smoke.mjs       Playwright 37 项端到端交互检查与截图
```

## 运行

```sh
# 默认监听 127.0.0.1:8080，静态目录默认 ./web（在仓库根目录运行）
go run ./cmd/facetproxy
# 自定义地址 / 静态目录
go run ./cmd/facetproxy -addr 127.0.0.1:18036 -web ./web
# 或用环境变量
FACET_ADDR=127.0.0.1:18036 go run ./cmd/facetproxy
```

浏览器打开 `http://127.0.0.1:8080/`。代理与页面同源，前端通过
`/api/explore` 获取载荷；也可以直接用 curl 对接（见下）。

## 测试与验证

```sh
go test ./... -count=1        # 领域引擎 + HTTP 契约（含错误映射/故障/静态资源）
go test -race ./...           # 竞态检测（32 并发 Explore / 32 并发 HTTP）
go vet ./... && gofmt -l .    # 静态检查与格式
npm test                      # Node 测试：检查点状态机、URL 编码、渲染契约
bash scripts/smoke.sh         # 构建二进制 + 随机空闲端口 + 33 项 curl 断言
```

浏览器级验证（本机已用 Playwright + Chromium 跑通 37 项检查并截图）：

```sh
go build -o /tmp/facetproxy ./cmd/facetproxy
/tmp/facetproxy -addr 127.0.0.1:18036 -web ./web &
FACET_URL=http://127.0.0.1:18036 SHOT_DIR=/tmp/facet-shots node scripts/browser-smoke.mjs
```

覆盖的浏览器行为包括：初始 26 条与稳定首尾 ID、包含后 7 条稳定序、不可用选项
保留并展示归因、审计抽屉的跳过项原因/来源与定位、清空恢复原序、
`交通+实时+华南` 组合空结果、只移除华南后相关候选恢复而华南仍不可用、
返回 `cp-1` 检查点后顺序与跳过项溯源、选中跳过值的 chip 可移除、
两种代理故障的中文异常条与恢复、移动端布局与控制台无错误。

## HTTP API

### `GET /api/explore`（或别名 `GET /api/payload`）

条件用重复的 `c` 参数编码：`c=<facetKey>.<value>.<mode>`，`mode` 为
`include|exclude`。例如：

```sh
curl 'http://127.0.0.1:8080/api/explore?c=domain.weather.include'
curl 'http://127.0.0.1:8080/api/explore?c=domain.transport.include&c=freq.realtime.include&c=region.south.include'
curl 'http://127.0.0.1:8080/api/explore?c=format.csv.exclude'
```

也支持 `POST /api/explore`：

```json
{
  "conditions": [
    { "facetKey": "domain", "value": "transport", "mode": "include" },
    { "facetKey": "freq", "value": "realtime", "mode": "include" }
  ],
  "fault": ""
}
```

成功响应是可直接渲染的扁平载荷（节选）：

```json
{
  "ok": true,
  "requestId": "9469e05f…", "sequence": 2, "proxy": "facet-result-proxy",
  "snapshot": { "id": "open-data-catalog-2026-12-08", "digest": "45732f19d940c3bc",
    "recordCount": 26, "facetCount": 6 },
  "conditions": [], "totalCount": 26, "resultCount": 26,
  "resultOrder": ["ds-001", "ds-002"],
  "records": [ { "id": "ds-001", "rank": 0, "title": "…", "source": { "name": "…", "feed": "…" }, "values": {} } ],
  "facets": [ { "key": "region", "label": "覆盖区域", "activeCount": 1, "options": [
    { "value": "overseas", "label": "海外", "count": 0, "baselineCount": 2,
      "state": "none", "available": false, "skipped": false,
      "reason": "当前其他条件下该选项命中 0 条；移除条件「包含 数据领域「气象监测」」后，该选项可恢复 2 条候选记录。",
      "blockers": [ { "facetKey": "domain", "value": "weather", "mode": "include",
        "restoredCount": 2, "reason": "移除条件「…」后…", "source": { "feed": "weather-obs/v3" } } ],
      "source": { "name": "UN M49 区域字典", "feed": "region-m49/v1" } }
  ] } ],
  "activeChips": [ { "facetKey": "domain", "value": "weather", "mode": "include",
    "modeLabel": "包含", "label": "包含 数据领域「气象监测」", "source": {} } ],
  "skipAudit": [ { "kind": "payload_skipped|unavailable|selected_blocked",
    "facetKey": "domain", "value": "energy", "selected": false, "reason": "…", "source": {} } ]
}
```

### 其他端点

- `GET /healthz` — 存活与本地-only / 快照摘要。
- `GET /api/snapshot` — 原始不可变快照（分面定义 + 记录 + 摘要）。
- 静态资源：`/`、`/styles.css`、`/js/*.js` 由同一代理托管。

### 异常与故障注入（异常时给出原因）

错误响应统一为 `{ "ok": false, "error": { "code", "message", "reason",
"source", "retryable", "details" }, "requestId", "sequence" }`：

| 场景 | HTTP | `code` | 原因要点 |
| --- | --- | --- | --- |
| 条件 token 格式错误 | 400 | `malformed_condition` | 期望 `facetKey.value.mode` |
| 模式非法 | 400 | `invalid_mode` | 仅支持 `include/exclude` |
| 未知分面 / 选项 | 400 | `unknown_facet` / `unknown_facet_value` | 列出本快照可用项 |
| 同值既包含又排除 | 400 | `conflicting_condition` | 要求先移除其一 |
| JSON / 方法错误 | 400/405 | `invalid_json` / `method_not_allowed` | 可直接展示 |
| 未知快照 | 404 | `unknown_snapshot` | 给出当前快照 ID 与摘要 |
| `?fault=upstream` | 502 | `mock_upstream_failure` | 模拟上游 503，代理中止下发 |
| `?fault=timeout` | 504 | `mock_upstream_timeout` | 模拟 2000ms 超时 |
| `?fault=badpayload` | 502 | `mock_upstream_bad_payload` | 载荷未通过可渲染契约 |
| 未知 fault | 400 | `unknown_fault` | 列出支持的故障类型 |

前端顶部「代理故障模拟」下拉会带上对应 `fault`；异常条展示中文原因、来源与
请求编号，提供「重试本次请求」与「切回正常代理」。代理包内不创建任何出站
HTTP 客户端（`TestNoOutboundHTTPClientInSource` 扫描守护），所有“上游”均为
进程内确定性模拟。

## 设计说明

- **稳定身份而非数组下标**：记录主键是 `Record.ID`，原始顺序由 `Rank` 固化；
  过滤保序、检查点恢复保序、UI 永远按载荷顺序渲染。
- **快照单一事实源**：计数与结果都在 `facet.Explore` 内从同一 `*Snapshot`
  计算；摘要用于跨请求核对，避免计数与结果来自不同版本。
- **解释即数据**：原因不是前端文案猜测，而是引擎用反事实计数算出的阻断链，
  因此 Go 测试、curl 冒烟与浏览器检查可以针对同一段原因文本断言。
- **无构建前端**：原生 ESM + 模板字符串渲染，`render.js` / `history.js`
  不依赖 DOM 即可被 Node 测试导入；Go 测试通过 `httptest` 覆盖完整 HTTP 契约。
