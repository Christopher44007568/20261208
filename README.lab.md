# 容器查询降级实验室（Container Query Fallback Lab）

一个全栈实验室，用于验证 CSS 容器查询（Container Query）的能力检测、降级到等价尺寸监听的行为，以及配套的 Go 请求代理与“带任务身份、可续作”的暂存记录。

## 目录结构

```
cmd/cqlab/main.go            服务入口（静态托管 + API）
internal/proxy/              Go 请求代理：success / offline / timeout，保留响应时间
internal/staging/            暂存存储：任务身份、孤儿标记、续作、JSON 持久化
internal/api/                HTTP 路由与处理器
web/
  index.html / css/lab.css   实验室界面（含真实 @container 规则与降级属性两套样式）
  js/detect.js               CQ 能力检测（CSS.supports + @container 规则回读）
  js/breakpoints.js          双引擎共享的断点/列数判定
  js/resize-observer.js      共享 ResizeObserver（引用计数，杜绝重复订阅）
  js/size-observer.js        统一测量路径（RO 优先，无 RO 时轮询降级）
  js/engines/                native-engine / fallback-engine / engine-manager
  js/selection.js            与视图、引擎解耦的选择状态
  js/component.js            表格/卡片自适应组件，仅重算自身容器
  js/api-client.js           代理客户端，记录每次调用响应时间
  js/staging-client.js       暂存客户端，源对象删除后续作
  test/                      Node 原生测试运行器 + 轻量假 DOM
```

## 运行

```bash
go run ./cmd/cqlab -addr :8080 -static web -data data/staging.json
# 浏览器打开 http://localhost:8080
```

可调参数：`-latency`（成功模式模拟延迟）、`-timeout`（超时模式触发时长）。

## 测试

```bash
go test ./...                          # 后端：代理模式/响应时间、暂存孤儿/续作/持久化、HTTP 链路
cd web && node --test "test/**/*.test.js"   # 前端：检测、双引擎一致性、订阅去重、选择保持
```

## 需求落点

- 支持检测与降级：`web/js/detect.js` 分层检测，不支持时 `resolveEngine` 选择 `fallback`，由 `SizeObserver` 做等价尺寸监听。
- 桌面 / 窄屏 / 嵌套一致：两引擎共用 `breakpoints.js` 的同一阈值，同宽度产出相同 `band` 与 `columns`（测试 `engines.test.js` 断言状态完全一致）。
- 切换不丢选择：`SelectionStore` 以稳定 item id 为键，独立于视图与引擎；表格/卡片切换、引擎切换均不触碰选择。
- 嵌套只重算相关组件：每个组件只订阅自己的容器元素，`engines.test.js` 验证内层变化不触发外层重算。
- 切回原生不重复订阅：所有引擎共用一个 `SharedResizeObserver`，按元素引用计数；`engine-manager` 切换时先释放再重建，断言底层 `observe` 数始终为每元素 1。
- 代理离线/超时/成功且保留响应时间：`internal/proxy` 三种模式都写入 `responseTimeMs`，指标按模式聚合平均响应时间与超时数。
- 源对象删除后的暂存续作：`staging.MarkSourceDeleted` 将记录置为 `orphaned` 而非删除，记录带 `taskId` 任务身份与完整 payload，可 `resume` 后续作，并持久化到 JSON。
