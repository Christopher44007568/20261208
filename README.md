# 布局偏移归因工具（Layout Shift Attributor）

将页面元素位移归因到 **图片、字体、异步区块、用户交互** 四类来源，支持按来源筛选并高亮真实容器；测量遮罩不拦截页面点击，重跑场景会清除旧会话，隐藏元素的变化不计入结果。配套一个 Go 实现的 mock server，为重放场景提供“一次超时调用”。

## 目录结构

```
cmd/mockserver/main.go   # mock server 入口
server/                  # Go HTTP 服务与一次超时状态机（含测试）
web/
  index.html             # 演示页：四个偏移场景 + 记录/日志面板
  css/styles.css
  js/core.js             # 纯逻辑：分类、编号、过滤、容器解析（无 DOM 依赖）
  js/dom.js              # 浏览器胶水层：信号采集 + 非交互遮罩 + 高亮
  js/app.js              # 演示页接线
  tests/                 # Node 内置测试运行器用例
```

## 运行

```bash
# 启动 mock server（默认 :8080，被占用时可用 -addr 换端口）
go run ./cmd/mockserver -addr 127.0.0.1:8080 -web web

# 浏览器打开
open http://127.0.0.1:8080/
```

可调参数：`-timeout-delay-ms`（超时调用延迟，默认 1500）、`-normal-delay-ms`（正常调用延迟，默认 180）。

## 测试

```bash
go test ./...                 # Go 状态机 + HTTP 层测试
cd web && npm test            # 纯逻辑与 DOM 胶水层测试（node --test）
```

## Mock server：一次超时调用与重放

- `GET /api/async?session=<id>`：该 session 的**第一次**调用睡眠超过客户端超时并返回 `504`，之后所有调用快速返回 `200`。
- `GET /api/image`、`GET /api/font`：共享同一套每 session 一次的超时状态机，用于模拟延迟图片/字体。
- `POST /api/replay?session=<id>`：清除该 session 的旧调用日志并重新挂上“一次超时”，重放时差异可复现。
- `POST /api/reset`：清空全部 session 与日志。
- `GET /api/logs?session=<id>`：返回调用序号、端点、是否超时、状态码、延迟与时间，便于定位两次运行的差异。

不同 session 互相独立；调用日志在内存中维护并通过接口暴露。

## 需求落点

- **四类来源归因**：`core.js` 的 `classifyShift` 按优先级 `用户交互 > 图片 > 字体 > 异步区块` 判定；信号来自图片 `load`、`document.fonts` 的 `loadingdone`、异步区块 `MutationObserver`、点击与 `hadRecentInput`，并使用 900ms 归因时间窗。
- **筛选来源后高亮真实容器**：`findAttributionContainer` 沿 DOM 祖先链选择包含位移矩形的最内层真实容器（跳过遮罩节点）；筛选变化后只渲染匹配来源的高亮框与记录。
- **遮罩不影响被检查页面**：遮罩挂在独立 `div` 的 closed shadow DOM 中，host 与每个高亮框都内联 `pointer-events: none`，不注册任何会阻断事件的监听；fixed 定位且宽高为 0，不参与文档布局，因此不会改变页面点击或引入新的偏移。
- **重跑清除旧会话**：`ShiftAttributor.rerun()` 清空记录、遮罩、信号与快照，并通过 `SessionManager.resetForRerun` 分配新的任务编号；演示页同时调用 `/api/replay` 清掉服务端该 session 的旧日志。
- **隐藏元素不计入**：`isHiddenEntry`/`isHidden` 会过滤 `display:none`、`visibility:hidden`、无 `getClientRects` 或零面积盒子，隐藏变化不产生记录，`getRecords()` 再次兜底剔除。
- **对象/筛选/版本变化后不延续旧任务编号**：指纹 `v=版本|target=目标|sources=筛选` 任一变化都会新建会话与 `task-N` 编号，记录编号在新任务下从 `shift-1` 重新开始（见 `recordFingerprint` 与 `SessionManager`）。

## 检测模式

- 优先使用 `PerformanceObserver` 的 `layout-shift` 条目及其 `sources` 归因。
- 不支持时退化为 `requestAnimationFrame` 快照 diff，对带 `data-shift-tracked` 的元素比较矩形变化。
- 演示页所有可能位移的节点均带 `data-shift-tracked`，保证两种模式下都可观测。
