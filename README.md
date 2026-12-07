# Office 粘贴内容桥（Office Paste Content Bridge）

从 Word / Excel / PowerPoint 等办公文档复制 HTML 并粘贴到编辑器时的本地
解析与清洗桥：解析标题、表格、图片引用和批注，过滤不安全样式与脚本，支持
取消回滚、分块导入和失败图片占位。

## 组件

- `internal/sanitizer`：HTML 白名单清洗器。删除 `script`/`iframe`/`style`
  等危险元素、`on*` 事件属性、`javascript:`/`vbscript:`/`file:` 等危险 URL，
  并对内联 `style` 做属性级白名单过滤（剥离 `mso-*`、`expression()`、
  `url(javascript:...)`、`position` 等）。HTML 注释（含 Office 条件注释）
  一律不进入编辑值。
- `internal/officepaste`：Office 标记预处理。
  - `MsoTitle` / `MsoHeadingN` / `outline-level` 段落提升为真实 `h1`–`h6`；
  - Word 批注（`MsoCommentText`、`commentid`、`_com_` 锚点）提取为结构化
    `annotations`，正文转为 `aside.paste-annotation` 与 `sup` 引用标记；
  - VML `v:imagedata` 转为普通 `img`，所有图片保留 `data-paste-src` 来源。
  - 按序列化字节大小切块（默认 64 KiB），供前端逐块插入。
- `internal/bridge`：本地 HTTP 服务，服务名 “Office paste content bridge”。
  每个响应同时通过 `X-Office-Paste-Bridge-Version` 响应头和 JSON 体的
  `bridgeVersion` 字段标明版本，便于定位构建差异。
- `web/static`：编辑器前端。粘贴时拦截 `text/html`，先弹预览；确认后按块
  异步导入（块间让出事件循环，大段粘贴不阻塞输入），取消则通过事务
  回滚到粘贴前的内容且撤销栈不变；图片加载失败时替换为带原始来源的占位。

## HTTP 接口

- `GET /api/health`：健康检查与版本。
- `GET /api/version`：返回 `service` 与 `bridgeVersion`。
- `POST /api/paste`：请求体 `{ "html": "...", "chunkSize": 8192, "source": "word" }`，
  返回 `chunks`、`annotations`、清洗 `stats`、`warnings` 与版本信息。
  请求体上限 16 MiB，超限返回 413。

## 运行与测试

```bash
go run ./cmd/office-paste-bridge -addr 127.0.0.1:8765
# 浏览器打开 http://127.0.0.1:8765/

go test ./...                 # Go 单元与接口测试
node --test web/static        # 前端纯逻辑测试（撤销栈/分块/版本校验）
```

## 需求对照

- 取消导入：`undoStack.begin()` 事务在取消时 `rollback()`，恢复原内容且
  不产生撤销记录；确认时仅新增一条事务。
- 大规模粘贴不阻塞输入：后端按字节分块，前端 `setTimeout(0)` 逐块插入，
  每块之间让出主线程。
- 隐藏脚本不进入编辑值：脚本元素整棵丢弃，事件属性与危险协议被剥离，
  并有测试覆盖。
- 资源失败保留占位和来源：`error` 事件把 `img` 替换为
  `.paste-image-placeholder`，其中 `data-paste-src` 保留原始引用。
