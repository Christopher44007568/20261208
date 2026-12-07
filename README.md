# 20261208

Repository initialized for 20261208.

# SVG foreignObject 清洗器

本地联调的「SVG foreignObject 清洗器」：原始 SVG 先进入**隔离区**只读查看，
完成结构、脚本、事件与外部引用检查后，只有**清洗后版本**能进入主画布；
缩放和平移基于清洗后 SVG 的 `viewBox`，保持图形完整不裁剪。

## 架构

- `cmd/svg-sanitizer`：Go 本地服务入口（仅用标准库，无第三方依赖）。
- `internal/sanitizer`：基于 XML token 流的清洗器。
- `internal/storage`：文件存储、记录状态机、只读原件（`0444`）。
- `internal/api`：HTTP 接口与统一响应信封。
- `web/`：原生 HTML/CSS/JS 前端（隔离区 / 主画布 / 检查详情）。

## 运行

```bash
go run ./cmd/svg-sanitizer -addr 127.0.0.1:8080 -data ./data -web ./web
# 打开 http://127.0.0.1:8080/
go test ./...
```

## 隔离与放行规则

1. 原始文件写入 `data/raw/<id>.svg`，权限 `0444`，服务端与前端均不修改原件。
2. 隔离区用**完全沙箱化**的 iframe（`sandbox=""`，blob URL）预览原件，
   不执行脚本、不可同源访问、不可表单提交或顶层导航。
3. 清洗器检查并处理：
   - 结构：非良构 XML、根元素非 `<svg>`、DOCTYPE 实体（含 billion laughs 风险）一律拒绝；
   - 脚本：`<script>` 整棵子树、`<?xml-stylesheet?>` 处理指令移除；
   - 事件：所有 `on*` 事件属性移除（含 `foreignObject` 内 XHTML 元素）；
   - 外部引用：`href/src/xlink:href/action/...` 中任何带 scheme、协议相对
     （`//host`）、`javascript:`/`vbscript:`/`file:` 的引用移除，
     片段（`#id`）、`data:` 与相对路径保留；
   - 样式：`@import`/`@namespace`、CSS `url(...)` 外部地址、`expression()` 移除。
4. `foreignObject` 元素本身及其几何属性保留，仅清洗其内部危险节点，
   并在 findings 中记录 `foreignobject_scrubbed`。
5. `viewBox` 等几何属性原样保留，主画布的缩放/平移作用在清洗后版本上。

## 确认前不标记成功

清洗结果写回后记录状态为 `sanitized_pending_confirmation`，**不会**把
foreignObject 清洗标记为成功：

- 用户「确认放行」→ `confirmed`，此时清洗才标记成功，主画布渲染清洗后版本；
- 用户「取消放行」→ `canceled`，主画布恢复占位，原件仍留在隔离区；
- 结构不合格 → `rejected`，不产生清洗文件，不可进入主画布。

## 版本身份

记录 ID 取原件 SHA-256 的前 16 位，文件**名不参与身份判定**：

- 同名但内容不同 → 生成不同记录 ID（新版本，不会误判为同一版本）；
- 内容完全一致的重复上传 → 返回 `already_exists` 指向既有记录。

## 约定响应字段

统一信封：`ok`、`code`、`record` / `records`、`error`。

| 场景 | HTTP | `code` |
| --- | --- | --- |
| 清洗完成待确认 | 201 | `pending_confirmation` |
| 重复内容 | 200 | `already_exists` |
| 结构不合格 | 422 | `rejected` |
| **无记录** | 404 | `not_found` |
| **服务故障**（存储/网络/5xx） | 500 | `service_fault` |
| 非法状态转换 | 409 | `conflict` |

「无记录」与「服务故障」始终通过独立 `code` 与 HTTP 状态码区分，
前端据此分别提示，绝不把后端故障误报成数据不存在，反之亦然。

## API

- `POST /api/sanitize`（multipart 字段 `file`）
- `GET /api/records`、`GET /api/records/{id}`
- `POST /api/records/{id}/confirm`、`POST /api/records/{id}/cancel`
- `GET /api/data/raw/{id}`（原件，`Content-Disposition: attachment` + `nosniff`）
- `GET /api/data/clean/{id}`（清洗后 SVG，主画布唯一数据源）
