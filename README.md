# 20261208

Repository initialized for 20261208.

## HTML 内联脚本风险报告器

识别 HTML 中的内联脚本风险：事件属性（`onclick` 等）、危险 URL
（`javascript:`/`data:`/`vbscript:`）、动态样式（`expression()` 等）与隐藏
iframe。报告保留标签、事件与 URL 原始上下文，仅按文本渲染，绝不执行被检查内容。

### 运行

```bash
go build -o reporter . && PORT=8471 ./reporter
# 打开 http://localhost:8471
```

### 功能

- 逐项查看原始上下文（弹窗文本渲染），并为每项选择修复策略：移除属性 / 移除元素 / 置空 URL。
- 修复一项后重新扫描，报告只显示剩余问题，剩余数量实时更新。
- 批量移除只作用于勾选的风险项；导出报告前强制重新扫描。
- 接口模拟器异常流程：`?simulate=degraded|fail|timeout` 返回备选数据，响应始终带明确 `status`（`ok`/`degraded`/`error`）与 `fallback` 标记。
- 页面恢复可见（`visibilitychange`）时，无论上次报告成功或失败，都会清理本次会话缓存。

### 接口

- `POST /api/scan` `{html}` → `{status, fallback, risks[]}`（含标签、属性、值、上下文、行号、偏移）
- `POST /api/fix` `{html, actions[{id, strategy}]}` → `{status, html, applied, skipped}`
- `GET /api/health` → `{status: "ok"}`
