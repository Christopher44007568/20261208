# 20261208

Repository initialized for 20261208.

## 组件状态探测

演示“组件状态探测面板”：选择页面元素后展示其属性、可访问名称、事件监听和最近状态变化。

### 运行

```sh
go run .          # 默认监听 :8080，可用 ADDR=127.0.0.1:9090 覆盖
```

打开 http://localhost:8080 后点击“打开组件状态探测面板”。

### 行为约定

- `GET /api/test-endpoint`：Go 提供的测试端点，始终返回 503 与明确状态（`status: failed` + 错误码），供面板展示失败响应。
- 组件探针只记录诊断信息（`POST /api/diagnostics`），面板操作不写入业务事件（`POST /api/events`），两类记录服务端分离存储。
- 关闭面板后清理全部探针（MutationObserver、元素选择器、高亮层、面板 DOM 与状态）；重新打开时从元素实时属性读取当前组件版本。
- 固定一条状态变化后，新变化只进入“最近状态变化”列表，不覆盖已固定证据；解除固定后才可再次固定。
- 重复执行同类探测动作时，每轮都记录来源版本（`sourceVersion`）与错误点（`errorPoint`），逐轮追加互不覆盖。

### 测试

```sh
go test ./...                    # Go 端点测试
cd e2e && npm install && npm test  # jsdom 端到端冒烟测试（22 项）
```
