# 模板注入预览隔离器（Template Injection Preview Isolator）

本地联调的模板注入预览工具：Go 后端负责渲染、失败重试与请求身份保留，前端在
隔离区域（sandboxed iframe）预览。模板内的变量、条件、循环被安全渲染，任何
内嵌脚本都不会执行，导出结果同样不包含可执行脚本。

## 能力对照

| 需求 | 实现 |
| --- | --- |
| 变量 / 条件 / 循环渲染 | 自研安全模板引擎（`internal/engine`），无 `text/template` 代码执行面 |
| 不执行模板内嵌脚本 | 插值统一 HTML 转义；渲染结果与导出经 `Sanitize` 剥离 `script`/事件属性/危险 URL；预览 iframe `sandbox=""` |
| 语法错误定位到行和表达式 | `engine.Error` 携带 1-based 行、列与表达式，前端可一键跳转到对应行 |
| 循环保护停止后仍可编辑 | 预算耗尽返回 `loop_stopped` + 已生成的部分输出，HTTP 仍为 200，编辑器不受影响 |
| 修正后只重渲染目标模板 | 渲染按模板 ID 路由，互不影响 |
| 失败重试保留原请求身份 | `X-Request-Id` 标识请求，服务端快照原始 payload；重试复用身份并累加 attempt |
| 旧记录只读、操作不中断 | 记录 append-only，仅提供 GET；删除/修改返回 405，列表查询不阻塞渲染 |
| 导出不含可执行脚本 | 导出文档内嵌 CSP `script-src 'none'`，且经过同一套 sanitizer |

## 模板语法

```text
{{ variable }}
{{ user.name }}
{{if age >= 18 }} ... {{elseif age >= 13}} ... {{else}} ... {{endif}}
{{each item in items }} ... {{ item }} ... {{endeach}}
```

- 表达式支持字面量、点路径、`+ - * / %`、比较、`&& || !` 与括号。
- 所有 `{{ ... }}` 输出都做 HTML 转义；静态 HTML 标签保留但经过消毒。
- 循环预算默认 10000 次迭代，可在请求中用 `loopBudget` 调整。

## 运行

```bash
go run ./cmd/server            # 默认 127.0.0.1:8080
ADDR=127.0.0.1:9090 go run ./cmd/server
```

打开 `http://127.0.0.1:8080/`，左侧选择/新建模板，中部编辑源码与 JSON 变量数据，
右侧查看只读操作记录。勾选「模拟首次失败」可演示自动重试与请求身份保留。

## HTTP 接口

- `GET/POST /api/templates`，`GET/PUT /api/templates/{id}`
- `POST /api/templates/{id}/render` —— 渲染（支持 `X-Request-Id`、`failOnce`、`loopBudget`）
- `GET  /api/templates/{id}/export` —— 下载消毒后的独立 HTML
- `GET  /api/records`、`GET /api/records/{id}` —— 只读记录（支持 `requestId`/`templateId`/`limit` 过滤）

渲染响应状态：`ok` / `error`（带 `diagnostics`）/ `loop_stopped`（带部分输出与
`loopStopped` 预算信息）。

## 测试

```bash
go test ./...          # 引擎、存储、HTTP 集成测试
go test -race ./...    # 并发竞态检测
```

## 目录结构

```
cmd/server          进程入口与演示模板
internal/engine     词法/解析/求值/渲染/HTML 消毒（纯标准库）
internal/store      模板存储、请求身份快照、append-only 只读记录
internal/api        HTTP 路由、重试编排、渲染与导出
web                 单页前端（隔离 iframe + 只读记录面板）
```
