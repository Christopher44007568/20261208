# TraceDeck · 浏览器端交互轨迹重放台

一个零外部依赖的交互轨迹录制与安全重放演示。Go 标准库提供内嵌静态页面和只读
接口桩；浏览器端原生 JavaScript 记录指针、键盘、滚动、弹层与目标版本变化，
并支持从任一检查点分叉续录。

## 运行

```bash
go run .
# 默认 http://127.0.0.1:8080
ADDR=127.0.0.1:9000 go run .
```

服务不读取环境变量以外的外部资源，页面不加载 CDN、字体或第三方脚本。

## 操作路径

1. 点击“开始录制”，在中央订单工作台输入、滚动、点击“查看优惠”或移动指针。
2. 时间线任一事件都可“检查点”标记、“续录”分叉或“回放”到该节点。
3. “扰动布局”与“替换目标节点”会提升目标版本；重放按稳定 ID、语义键与标签
   依次重新绑定。
4. 从检查点继续时旧轨迹自动进入“历史轨迹”，新分支保留父轨迹与检查点引用。
5. “停止重放”释放事件监听、提交守卫和全部计时器；右侧“资源状态”会归零。

“支付口令”字段只记录脱敏标记，按键、值、检查点状态与本地存储均不包含其内容。

## 安全语义

- 重放不会调用原生 `click()`、`form.submit()` 或发送提交请求，只执行安全视觉
  状态与提交拦截计数。
- 重放期间捕获 `submit` 并立即 `preventDefault`，真实提交计数保持不变。
- 任一节点无法解析目标或发生运行时异常，重放立刻停止，并在 `STOP NODE` 和
  节点编号中显示明确停点。
- `runtime` 显示当前监听器和计时器数量，便于检查停止后的资源释放。

## 接口桩

```text
GET  /api/health          服务存活与 externalResources:false
GET  /api/stub/targets    版本化目标清单与 selectionChanged:false
POST /api/stub/replay     纯校验事件/检查点，不执行副作用
```

`POST /api/stub/replay` 返回 `submitSuppressed`、`sensitiveOmitted`、
`externalResources:false`、`selectionChanged:false` 与
`sideEffectsPerformed:false`。接口桩不持有页面状态、不访问网络或文件，也不
改变页面选择。

## 测试

```bash
go test ./...
npm test
```

Go 测试覆盖静态页面、CSP、只读目标清单、纯重放校验、敏感载荷拒绝与提交抑制。
Node 测试覆盖状态白名单、敏感事件脱敏、检查点与历史归档。

调试态可读取 `window.__traceBench.getState()`；`stopAll()` 可统一释放录制与
重放资源。
