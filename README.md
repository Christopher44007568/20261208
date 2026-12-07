# 20261208

## 翻译缺失回退解释器

全栈演示项目：Go 提供带模拟延迟的 mock API，前端展示翻译键在
**地区变体 → 基础语言 → 默认语言** 之间的回退命中顺序，并对每个决策给出可追溯原因。

### 核心规则

- 回退链按顺序求值：`zh-CN`（地区变体）→ `zh`（基础语言）→ `en`（默认语言），命中非空值即停止。
- 空字符串是“已定义但非有效译文”，状态记为 `empty`，回退继续，绝不被选为译文。
- 资源包整体不存在记为 `absent`，键未定义记为 `missing`，均继续回退。
- 修改资源包后只重算受影响键（链上来源内定义的键 + 改动键本身），全量刷新计数器保持不变。
- 删除来源对象（删除某个键）后恢复原候选列表，解释结果按行更新，不刷新整个列表。
- 每次变更产生不可变版本快照，支持任意两个版本的单元格级差异比较。
- 所有数据接口带可配置模拟延迟与 `ETag`/`X-Version`，客户端可用 `If-None-Match` 得到 `304`。

### 目录结构

- `internal/i18n`：领域模型、回退解释器、版本化存储、增量重算缓存（含单元测试）。
- `internal/api`：HTTP mock API（延迟、304、补丁、版本对比，含集成测试）。
- `web`：原生 HTML/CSS/JS 界面，JS 回退逻辑与 Go 语义镜像（含 Node 测试）。
- `cmd/server`：服务入口，静态资源通过 `go:embed` 一并打包。

### 运行

```bash
go run ./cmd/server -addr :8080 -delay 400ms
# 打开 http://localhost:8080
```

### 测试

```bash
go test ./...
node --test web/app.test.mjs
```

### API

- `GET /api/state`：当前版本与完整资源包（支持 `If-None-Match`）。
- `GET /api/explain?locale=zh-CN&key=login.button`：单键回退解释；不带 `key` 返回缓存的全量解释与统计。
- `POST /api/patch?locale=zh-CN`：单元格变更，`value` 为字符串（含 `""`）或 `null`（删除键），返回受影响键与更新后的单行解释。
- `GET /api/versions`：版本历史。
- `GET /api/diff?from=1&to=3`：版本间单元格级差异。
- `GET /api/health`：健康检查与当前模拟延迟。
