# RTL Scroll Direction Lab

一个用 Go 提供静态页面与版本化模拟 API 的 RTL 滚动方向调试器。页面并排运行
LTR / RTL 容器，对横滑、滚轮、键盘方向键和程序化滚动做真实位移采样，并把结果
交给 Go 模拟器逐项对照。

## 运行

```bash
go run . -addr 127.0.0.1:8080
```

打开 `http://127.0.0.1:8080/`。

```bash
go test ./...
node --test web/scroll-model.test.mjs
```

## 调试契约

- 内容节点顺序固定为 DOM 源顺序 `01 → 08`。内容方向只改变文本方向；滚动轨道与
  外层容器方向隔离，切换 LTR/RTL 不会反转节点。
- 两个容器同时保留：LTR 使用正向 `scrollLeft`，RTL 自动检测浏览器的
  `negative` / `reverse` 模型，并以同一逻辑进度驱动自绘滚动条。
- 嵌套色板拥有自己的横向滚动容器。指针、滚轮和焦点进入内层时，事件归属内层并
  阻止冒泡到外层；面板会显示 `归属 · 内层/外层`。
- 键盘 `←` / `→` 和程序化按钮共用同一逻辑步进，再通过容器模型换算原生
  `scrollLeft`，因此同一方向、同一作用域得到相同位移。
- 事件筛选（动作、作用域、容器）只改变表格可见行；原始事件数组不会被删除，
  计数始终基于全量数据。
- `复制内容顺序` 从源数据生成文本，不读取视觉位置或镜像结果。

## 模拟 API

`POST /api/simulate`

```json
{
  "version": "scroll-direction-debug.v1",
  "contentDirection": "rtl",
  "containerMode": "rtl",
  "scrollModel": "negative",
  "scope": "inner",
  "action": "keyboard",
  "intent": { "direction": "forward", "distance": 96 },
  "before": { "scrollLeft": 0, "scrollWidth": 1200, "clientWidth": 400 },
  "after": { "scrollLeft": -96, "scrollWidth": 1200, "clientWidth": 400 }
}
```

响应始终在 `version` 字段回传请求中的值，并返回与请求同构的
`before` / `actual` / `simulated` / `comparison` 数据。`comparison.matches`
表示实际原生位移、逻辑位移和 Go 预期在 1px 容差内一致。

`GET /api/health` 返回当前服务版本，页面右上角显示连接状态。
