# 20261208

Repository initialized for 20261208.

## 组件子树冻结分析器

定位"一次更新没有传播到子组件"的原因，展示被跳过的属性、上下文和缓存边界；
支持只重算选中子树并比较前后渲染次数。

### 结构

- `internal/freeze/` 领域模型、内存存储与 HTTP 请求处理器（Go）
- `cmd/server/` 本地联调服务器：静态资源 + `/api/` 请求处理器
- `web/` 分析界面与探针（`probe.js` 只旁路观察，不参与业务渲染）

### 运行

```sh
go test ./...
go run ./cmd/server   # 默认 http://127.0.0.1:8080，ADDR/WEB_DIR 可覆盖
```

### API（每个响应都带明确 `status`）

- `POST /api/sessions` `{scene}` → `created`；切换场景创建新会话
- `POST /api/sessions/{sid}/records` → `created` / `deduplicated`
  （相同来源在同一会话只对应一个结果，页面恢复可见后重报会被去重）
- `GET /api/sessions/{sid}/records` → `ok`，记录按调用先后（`seq`）返回
- `POST /api/sessions/{sid}/records/{rid}/recompute` → `recomputed`，
  记录选中子树重算前后的渲染次数对比
- `POST /api/sessions/{sid}/records/{rid}/fix` → `fixed`，
  修复后的旧原因保留在 `history` 中
