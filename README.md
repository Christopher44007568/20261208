# 20261208

# 层级块编辑工作台（Nested Block Workbench）

可嵌套的块编辑工作台：块支持折叠、拖拽、类型转换与跨层级移动，子树、引用关系与折叠状态随移动一起更新；
输入法（IME）组合期间阻止拖拽以杜绝重复内容；删除父块前子块先进入待处理区；Go 响应服务对所有端点
返回固定字段集合，空态与服务错误严格区分。

## 运行

```bash
# 后端 + 静态前端（默认 :8080）
go run ./cmd/server
# 浏览器打开 http://localhost:8080

# 可选环境变量
ADDR=:9000 WEB_DIR=./web go run ./cmd/server
```

## 测试

```bash
go test ./...          # Go 存储规则 + 响应信封契约
npm test               # 前端纯引擎规则（Node 内置 test runner，无依赖）
```

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `cmd/server/main.go` | HTTP 路由与静态文件服务 |
| `internal/blocks/` | 块树模型、移动/转换/删除/待处理区存储（带互斥锁） |
| `internal/api/` | 固定字段响应信封、HTTP 处理器 |
| `web/js/engine.js` | 浏览器侧纯函数引擎：移动、转换、删除、引用解析、IME 守卫、不变量检查 |
| `web/js/history.js` | 撤销/重做快照（含焦点与选区） |
| `web/js/render.js` | 块树、待处理区、引用列表的 DOM 渲染 |
| `web/js/api.js` | Go 服务客户端，严格区分 `empty` 与 `error` |
| `web/js/app.js` | 控制器：事件接线、拖拽落点、过滤、批量转换、撤销恢复 |
| `web/js/engine.test.mjs` | 引擎规则单测（8 个用例） |

## 需求与实现对照

1. **折叠 / 拖动 / 类型转换 / 跨层级移动**：`engine.js` 的 `toggleCollapse`、`moveBlock`（before/after/inside
   三种落点）、`convertBlocks`；Go 侧对应 `Store.Move`/`Convert`。
2. **移动后子块与引用保持正确**：块使用稳定 id，移动只改父子列表，永不重写 id；`resolveRefs` 按 id 解析引用。
3. **IME 组合期间拖拽不产生重复内容**：`compositionstart/end` 锁定拖拽手柄，`canStartDrag` 在组合态返回 false，
   被拒绝的拖拽不修改状态；`assertNoDuplicateBlocks` 作为不变量兜底，重复 id 直接抛错。
4. **层级块移动时子块、引用、折叠状态一起更新**：移动的是整棵子树（仅重挂根块），折叠标志与引用不动即随子树保留。
5. **撤销恢复位置和焦点**：`history.js` 每次变更前压入文档快照 + `focusId` + 选区，撤销/重做恢复树位置并还原焦点。
6. **批量类型转换保持块身份**：只改 `type` 字段，id、文本、子块、折叠状态保持不变；失败项逐个进入 `notCompleted`。
7. **删除父块前子块放入待处理区**：`deleteBlock` 先递归把子树移入 `pending`，父块本身也保留，可恢复或彻底清除。
8. **过滤变化后恢复操作层级**：过滤只收窄渲染的根 id（`filteredRootIds`），完整本地树保留，清除过滤即恢复完整层级。
9. **某步报错后明确未完成内容**：每个操作返回 `completedIds` 与 `notCompleted[{id, reason}]`，UI 横幅列出未完成项。
10. **Go 服务固定字段集合**：所有响应统一为 `status, data, error, errorCode, count, traceId`（见 `internal/api/envelope.go`）。
11. **空态与服务错误不混用**：零匹配返回 HTTP 200 + `status:"empty"` + 空数组；错误返回 4xx + `status:"error"` +
    填充 `error/errorCode`，`data` 恒为空数组，前端走两条独立分支。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/blocks?q=&type=` | 文档/过滤；零匹配为 `empty` |
| POST | `/api/blocks/move` | `{blockId, targetId, position}` |
| POST | `/api/blocks/convert` | `{ids[], toType}`，返回完成与未完成清单 |
| POST | `/api/blocks/delete` | 删除并把子树送入待处理区 |
| GET | `/api/pending` | 待处理区列表 |
| POST | `/api/pending/restore` | 恢复待处理子树到根层级 |
| POST | `/api/pending/purge` | 彻底清除待处理块 |
