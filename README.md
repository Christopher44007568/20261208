# 剪贴板能力降级器（Clipboard Capability Fallback）

处理异步剪贴板写入、权限拒绝、只读页面与旧浏览器回退的完整实现，包含浏览器端
ESM 模块、带响应版本的 Go 样例接口，以及两端的自动化测试。

## 目录结构

```
cmd/server/main.go        Go HTTP 服务入口（:8080）
internal/store/           线程安全的内存存储与版本号
internal/api/             响应信封（每个响应都带 version）
web/js/
  capabilities.js         能力检测（异步 API / execCommand / 只读页面）
  clipboard-client.js     写入策略与错误分类（拒绝、取消、只读、不支持）
  write-log.js            写入记录（格式、来源、隐藏格式去重）
  fallback-ui.js          手动复制区域与状态提示（成功/错误严格区分）
  controller.js           编排：降级流程、历史检查点、焦点恢复、销毁
  sync.js                 Go 接口客户端与“草稿/已同步”状态机
  index.js / demo.js      页面装配
web/test/                 Node 内置测试运行器用例（含最小 DOM 模拟）
```

## 运行与测试

```bash
# Go 端
go test ./...
go run ./cmd/server        # 启动后监听 :8080

# 浏览器端（零依赖，Node >= 18）
npm test

# 演示页面（需要把 web 指向 Go API，或同源静态托管）
(cd web && python3 -m http.server 8000)
```

## 需求与实现对照

- 异步写入：优先 `navigator.clipboard.writeText`，失败按错误类型决策，见
  `web/js/clipboard-client.js`。
- 权限拒绝：`NotAllowedError`/`SecurityError` 立即停止重试，展开手动复制区域，
  结果返回 `ok:false`，错误提示不会被标记为成功。
- 用户取消：`AbortError` 返回 `reason:'canceled'`，不显示成功、也不展开手动区域。
- 只读页面：能力检测命中后跳过任何写入尝试，直接给出手动复制区域。
- 旧浏览器回退：无异步 API 或异步写入出现非权限类错误时，使用
  `document.execCommand('copy')` 临时 textarea 方案；其失败仍降级为手动复制。
- 写入记录：每条记录包含 `format` 与 `source`；重复复制通过指纹去重，隐藏格式
  按内容合并，不叠加重复项（`web/js/write-log.js`）。
- 焦点恢复：打开降级界面前记录触发元素，关闭提示或从历史检查点返回后焦点还原。
- 历史检查点：每次打开手动区域 `pushState` 一个专属检查点，浏览器返回或关闭按钮
  都会关闭界面并销毁本轮专属状态（监听器、检查点、临时内容），下一轮从零开始。
- 显式销毁：`controller.destroy()` 移除 DOM、事件监听与写入日志，销毁后调用直接报错。

## Go 样例接口与版本号

所有响应使用统一信封，**每个响应都带 `version`**，错误响应也不例外，便于重复测试
断言固定检查点：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/clipboard/draft` | 保存草稿，`synced` 恒为 false，版本前进 |
| POST | `/api/clipboard/sync` | 服务端确认同步，`synced:true`，版本前进 |
| POST | `/api/clipboard/writes` | 记录一次写入的格式与来源 |
| GET | `/api/clipboard/{id}` | 查询单个表面状态 |
| GET | `/api/clipboard/versions/{version}` | 按版本号取回历史检查点 |

相同内容重复 sync/draft 属于幂等重放，响应带 `replay:true` 且不推进版本。

## 草稿完成不等于服务端已同步

`web/js/sync.js` 的状态机把本地草稿与服务端同步拆成两个独立标志：

- 本地编辑或 `saveDraft()` 只会让 `synced=false`，即使草稿已经完整保存。
- 只有 `/sync` 返回且内容在请求途中未被再次修改时，才置 `synced=true`。
- 两处同时改动同一表面时，任一方本地修改都会 `markDirty()`，飞行中的同步响应
  不会把过期内容标记为已同步；过期版本响应会被拒绝并保留服务端版本号供重试。
