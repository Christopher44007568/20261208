# 浏览器能力矩阵（Browser Capability Matrix）

检测浏览器的弹层、剪切板、方向、全屏和观察器 API 可用性，展示降级路径，
并内置一个**纯本地、不访问外部服务**的 Go 请求代理用于本地并发测试。

## 能力与状态语义

矩阵对每个能力入口始终区分四种状态，绝不把不同失败原因合并成“不支持”：

| 状态 | 含义 |
| --- | --- |
| `supported` | API 存在且当前可用 |
| `permission-denied` | API 存在，但用户/浏览器拒绝了权限（**不是** API 不存在） |
| `insecure-context` | API 存在，但需要安全上下文（HTTPS/localhost） |
| `unsupported` | API 确实不存在 |

覆盖的能力：Popover、Async Clipboard、Screen Orientation、Fullscreen（含厂商前缀）、
Observer（Intersection/Mutation/Resize）。每个入口都附带对应的**降级路径**。

关键规则：

- 权限拒绝（`SecurityError`/`NotAllowedError`/Permissions API `denied`）只记为
  `permission-denied`，永远不会被误报成 API 不存在。
- 非安全上下文优先判定为 `insecure-context`，而不是简单的 `unsupported`。
- 不持久化任何负面结果：切换页面（回到矩阵视图或点“重新检测”）会重新跑真实探针，
  旧的权限失败不会被永久缓存成“不存在”。
- 用户切换“模拟能力”时**只更新对应的那一个入口**并重新检测它，真实的
  `window/document/navigator/screen` 对象不会被修改，其它入口也不重跑。
- 不支持的能力始终保留并展示替代（降级）路径。

## 来源对象卸载与迟到结果

每个入口都可以“移除来源对象”（卸载）。卸载后该入口进入 `unloaded`，
此后才 resolve 的探针结果**不能写回矩阵状态或界面**，只会进入审计视图，
标记为 `late-after-unload`。重新挂载会以新的 generation 重新检测，
不复用卸载前的旧状态。实现见 `web/js/matrix.js` 的 generation 令牌机制。

## 本地 Go 请求代理

`cmd/proxy` 仅监听回环地址，对每个请求**独立**构造响应：

- 每次请求生成唯一 `requestId` 与自增 `sequence`，并发请求之间不共享、不串数据。
- 包内不创建任何出站 HTTP 客户端，`localOnly` 恒为 `true`，不访问外部服务。
- 同一进程同时托管 `web/` 静态页面、`/healthz` 与 `/api/probe`。

并发独立性由 `internal/proxy/proxy_test.go` 的 64 并发测试与
`TestNoExternalClientInSource` 守护（`go test -race`）。

## 目录结构

```
cmd/proxy/main.go          本地服务器入口（回环监听）
internal/proxy/            本地代理实现与测试
web/index.html             矩阵 / 审计 / 代理测试 三视图
web/js/capabilities.js     纯函数探针（可在 Node 下用合成环境测试）
web/js/matrix.js           状态机：生命周期、模拟、generation、迟到结果
web/js/audit.js            审计日志（迟到结果的唯一落点）
web/js/proxy-client.js     本地代理客户端与并发校验
tests/                     Node 测试（状态区分、模拟、卸载、重检测）
```

## 运行与测试

```bash
# 启动本地服务（默认 127.0.0.1:8080）
go run ./cmd/proxy -addr 127.0.0.1:8080 -static web

# Go 代理测试（含竞态检测）
go test ./... -race

# 前端能力矩阵逻辑测试
npm test
```

打开 `http://127.0.0.1:8080/` 即可使用矩阵。代理测试视图会对本地代理发起
单次或 8 个并发请求，并校验每个响应的 `requestId` 唯一且 `localOnly` 为真。
