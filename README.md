# 20261208 — 前端长任务归因器

记录长任务开始时的用户交互、路由和组件标记，把长任务拆分为可查看阶段，
并由 Go 响应服务按版本返回归因数据。

## 结构

- `web/longtask-attributor.js` — 前端归因器模块（ESM）
- `web/longtask-attributor.test.js` — Node 内置测试
- `web/index.html` — 浏览器演示页
- `internal/attribution/` — Go 版本化存储与 HTTP 处理
- `cmd/server/` — 响应服务入口（静态托管 `web/` + `/api/{version}/attribution`）

## 行为保证

- 任务开始时记录交互起点、路由、组件标记；`beginPhase`/`endPhase` 拆分可查看阶段
- `pause()` 后停止新采样，迟到的旧事件不会写入当前会话
- `switchSession()` 创建新身份，带旧身份的事件不进入当前归因
- 真实零耗时（`0ms`）与未采集（`null`，显示“未采集”）分开显示
- `cancel(taskId)` 收尾时清理临时句柄并移除监听/观察者
- 同类动作在提交回执到达前保持未确认，不重复提交
- 服务端按 `schemaVersion` 分桶，版本不匹配返回 409，旧结果不混入当前版本

## 运行

```sh
go run ./cmd/server        # 监听 :8080（ADDR 环境变量可覆盖）
go test ./...              # Go 测试
node --test web/*.test.js  # 前端模块测试
```
