# 可视化规则调试器（Go 接口桩）

一个零第三方依赖的 Go 实现：后端以 `net/http` 提供确定性样例规则图与调试
会话接口，前端用原生 SVG/JS 实现规则图逐节点高亮、变量编辑与同路径重放。

## 运行

```bash
cd rule-debugger
go run .                       # 默认监听 :8080
ADDR=:18081 go run .           # 端口被占用时自定义监听地址
```

打开 `http://localhost:<端口>/` 即可使用可视化规则调试器。

## 目录结构

```
internal/
  expr/      表达式分词、解析（递归下降）与安全求值
  engine/    不可变规则图模型、逐节点求值引擎、样例规则图
  session/   调试任务编号、版本绑定、取消、断点与重放管理
  httpapi/   HTTP 接口桩，统一响应信封并保留请求身份
web/         原生 HTML/CSS/JS 前端（通过 embed 内嵌到二进制）
```

## 需求对照

- 逐节点高亮条件、命中节点和最终结果：`engine.Evaluate` 为每个访问节点
  生成 `Step`（含条件表达式、命中布尔值、结果值），前端按 `cursor` 渲染
  命中/未命中/当前暂停/结果四种状态。
- 修改变量并重放同一路径：`POST /api/debug/replay` 使用变量副本重新求值，
  返回全新 `trace` 与 `highlightsCleared=true`；前端在调用前先清空旧高亮，
  重放后只渲染新路径，已失效高亮不会残留。
- 暂停位置可保留：重放后若原暂停节点仍在新路径上则保留 `pausedNodeId`，
  断点集合在重放前后保持不变；新路径不含该节点时不伪造暂停。
- 不修改原始规则和数据：引擎只读 `Graph`，变量在进入会话时复制；
  `TestOriginalDataNotMutated` 等测试验证求值与重放后原图、原始变量不变。
- 取消后任务编号不可继续：`cancel` 会删除会话并标记编号，之后 step/replay
  返回 `409 TASK_CANCELED`。
- 版本变化后旧任务编号失效：`POST /api/version/bump` 清空全部会话，
  旧编号的任何操作返回 `409 STALE_VERSION`；新任务编号单调递增、绝不重用，
  并绑定新版本号。
- 可重复核对的样例结果与请求身份：样例图和变量内置且确定性，相同输入永远
  得到相同路径；所有响应回显 `X-Request-ID`（未提供时生成并回传）。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/sample` | 获取样例规则图与默认变量 |
| POST | `/api/debug/start` | 发起调试任务，返回任务与完整 trace |
| POST | `/api/debug/step` | 高亮游标前进一个节点 |
| POST | `/api/debug/resume` | 运行到下一个断点或结束 |
| POST | `/api/debug/replay` | 用编辑后的变量重新生成路径 |
| POST | `/api/debug/cancel` | 取消任务，编号永久失效 |
| POST | `/api/debug/breakpoint` | 设置/取消节点断点 |
| POST | `/api/version/bump` | 模拟规则版本变化，旧任务全部失效 |

统一响应信封：

```json
{ "requestId": "req-...", "ok": true, "data": { } }
{ "requestId": "req-...", "ok": false, "error": { "code": "STALE_VERSION", "message": "..." } }
```

## 测试

```bash
go test ./...
```

覆盖表达式求值、规则图路径确定性、变量与原图不可变、任务取消、版本失效、
重放清游标/保留断点与暂停，以及 HTTP 层请求身份和错误码映射。
