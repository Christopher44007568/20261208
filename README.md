# 状态机可视化编辑器（可执行）

一个全栈的可执行状态机编辑器：Go 响应服务 + 原生 SVG 前端。支持状态 / 守卫 /
动作 / 默认转移的编辑、场景模拟、发布校验、旧版本导入迁移与增量重算。

## 功能与需求对应

- **可执行编辑器**：状态、转移（含守卫表达式、优先级、动作）、默认转移
  （`isDefault` 或事件留空）均可在画布与属性面板中编辑。
- **完整命中路径**：模拟返回每一步的状态、命中的转移、每个候选守卫的求值
  结果、执行的动作以及该步结束后的变量快照，前端按路径高亮状态与转移。
- **发布拦截**：重复优先级（同一来源、同一事件/默认桶内）或不可达状态
  （从初始状态 BFS 不可达）均为 error 级问题，`publish` 返回 422 阻止发布；
  同时拦截未知动作、悬空转移、守卫语法错误等。
- **重跑清除旧高亮**：修改变量后重跑当前场景，先清空旧的命中集合再渲染新
  路径，避免残留高亮（见 `webassets/graph.js` 与 `scripts/frontend-test.mjs`）。
- **旧版本导入 / 待映射区**：v1（`nodes`/`links`/`effects`）数据迁移到 v2；
  未声明的动作进入“待映射动作”区，可映射到现有动作或移除引用，未处理完不
  允许发布。
- **只对受影响内容重算**：`Analyzer` 对项目各逻辑区域做指纹 diff，重放/导入
  时仅重算被触碰的区域（如只改变量则跳过 states/transitions，复用缓存的可达
  性），响应中的 `changedKeys`/`skippedKeys` 展示实际重算范围。
- **本地资源 + 并发隔离**：前端资源通过 `go:embed` 打包进二进制，服务不发起
  任何外部请求；每个编辑会话拥有独立的项目、分析器与互斥锁，会话间互不影响，
  同一会话的请求串行化（`-race` 下测试通过）。

## 目录结构

```
cmd/server/              服务入口
internal/fsm/            核心领域逻辑（无 HTTP 依赖）
  types.go               数据模型
  expr.go                守卫/赋值表达式（词法 + AST + 求值）
  simulate.go            场景模拟与完整命中路径
  validate.go            发布校验（重复优先级、不可达状态等）
  migrate.go             v1 -> v2 迁移与未知动作待映射
  analysis.go            增量分析、指纹 diff、重放
  ops.go                 重放操作的应用
internal/server/         HTTP 服务、会话隔离、embed 静态资源
  webassets/             前端（原生 HTML/CSS/ES Module）
testdata/                接口冒烟测试数据
scripts/frontend-test.mjs  无依赖的前端高亮逻辑测试
```

## 运行

```bash
go run ./cmd/server -addr :8080
# 打开 http://localhost:8080
```

## 测试

```bash
go test -race ./...        # 后端单元 + HTTP + 并发隔离测试
node scripts/frontend-test.mjs
bash scripts/smoke.sh      # 对运行中的服务做端到端冒烟（可选）
```

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/sessions` | 创建隔离编辑会话 |
| GET  | `/api/sessions/{id}` | 读取会话快照 |
| PUT  | `/api/sessions/{id}/project` | 保存项目并增量分析 |
| POST | `/api/sessions/{id}/simulate` | 场景模拟，返回完整命中路径 |
| GET  | `/api/sessions/{id}/analysis` | 读取校验/可达性分析 |
| POST | `/api/sessions/{id}/publish` | 发布，存在 error 级问题时返回 422 |
| POST | `/api/sessions/{id}/import` | 导入 v1 旧数据，输出待映射动作 |
| POST | `/api/sessions/{id}/map-action` | 处理一条待映射动作 |
| POST | `/api/sessions/{id}/replay` | 重放操作流，仅重算受影响区域 |
| GET  | `/api/sessions/{id}/ops` | 查看已重放的操作日志 |

## 表达式语言

守卫与赋值支持数字、字符串、布尔字面量，变量引用，`+ - * / !`，比较
`< <= > >= == !=`，逻辑 `&& || !` 与括号；空守卫恒为真。发布前对所有守卫与
赋值表达式做纯语法检查，模拟时再结合变量求值。
