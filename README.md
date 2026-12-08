# 数据质量规则演练台（dq-rule-rehearsal-bench）

Go 编写的本地数据质量规则演练台与响应服务：用户编辑规则，用固定样例观察
命中与预期冲突。规则依赖图禁止成环（环阻止演练并返回环路径）；关闭一条规则
只重算它自身与下游依赖闭包；规则与固定样例分文件保存；修复规则后旧失败证据
按版本快照保留；重复导入样例不覆盖已有预期；删除原始对象后待确认内容不能进入
完成列表；恢复历史检查点会作废旧任务身份，再次演练必须领取新身份。

`cmd/dqbench` 运行 18 个边界用例与 7 个不变量场景，生成
`artifacts/boundary-data.json`（合计 25 项检查，全部 `pass`），并给出
`matched` / `error` / `pass` 等明确状态。`cmd/dqbenchd` 提供 HTTP 响应服务
与内嵌中文演练控制台（`web/`）。

## 运行

```sh
go test ./...                                   # 16 个测试覆盖全部不变量与 HTTP 契约
go run ./cmd/dqbench -o artifacts/boundary-data.json
go run ./cmd/dqbenchd -addr 127.0.0.1:18035 -data ./data -seed
# 控制台：http://127.0.0.1:18035/
```

仅使用 Go 标准库；`go.mod` 模块名为 `dqrulebench`。

## 代码结构

- `types.go` — 规则、样例、单元格、证据、待确认项、运行、检查点模型与稳定错误码。
- `evaluate.go` — 算子求值：`range`（闭区间）、`regex_mismatch`、`empty`
  （TrimSpace/缺失）、`len_gt`（rune 计数）、`eq`（枚举精确命中）、`dependency`
  （上游联动）；类型不匹配返回显式 `error` 状态而不是 panic。
- `graph.go` — 依赖图、环路径（如 `[rc_a rc_b rc_a]`）、拓扑序、下游闭包。
- `store.go` — `rules.json` 与 `samples.json` 分开原子写入；同 ID 导入保留已有
  预期，只有 `SetExpected` 可改；原始对象删除带墓碑。
- `engine.go` — 全量演练、规则×样例缓存、追加式版本证据、待确认队列、run 身份。
- `recompute.go` — 开关规则时只重算受影响闭包，校验无关缓存逐格保留。
- `reviews.go` — 确认/驳回/失效；源对象缺失时确认返回 `409 source_object_deleted`。
- `checkpoint.go` — 检查点快照与恢复；恢复推进栅栏世代，旧 run 标记 `stale`。
- `server.go` / `api_handlers.go` — HTTP 服务、JSON 错误信封、内嵌控制台。
- `boundary.go` / `scenarios.go` / `scenarios2.go` / `selftest.go` — 边界数据与
  七场景自检，`BuildReport()` 同时被命令、`GET /api/boundary` 与测试复用。

## HTTP API（明确状态码）

| 方法与路径 | 说明 | 关键状态 |
| --- | --- | --- |
| `GET /api/health` | 服务与栅栏世代 | 200 |
| `GET /api/boundary` | 边界数据 + 七场景报告 | 200 / 422 |
| `POST /api/seed/demo` | 载入 7 规则、14 固定样例 | 200 |
| `GET/POST /api/rules` | 列出 / 新建规则 | 200 / 201 / 409 |
| `PUT /api/rules/{id}` | 编辑修复（版本 +1，旧证据保留） | 200 / 404 |
| `POST /api/rules/{id}/enabled` | 开关规则并只重算依赖闭包 | 200（含 `recompute`） |
| `GET/POST /api/samples` | 列出 / 新建固定样例 | 200 / 201 |
| `POST /api/samples/import` | 同 ID 导入，不覆盖已有预期 | 200（含 `preservedRules`） |
| `PUT /api/samples/{id}/expected` | 唯一的预期修改入口 | 200 |
| `DELETE /api/objects/{id}` | 删除原始对象并失效待确认项 | 200 / 404 |
| `POST /api/rehearsals` | 全量演练；可带 `runId` 做身份栅栏 | 200；`409 cycle_blocked`（带 `cycle`）；`409 stale_task_identity` |
| `GET /api/runs/{id}` | 查询任务身份（`done`/`stale`） | 200 / 404 |
| `POST/GET /api/checkpoints` | 创建 / 列出检查点 | 201 / 200 |
| `POST /api/checkpoints/{id}/restore` | 恢复检查点并作废旧身份 | 200（含 `gen`、`invalidatedRuns`） |
| `GET /api/reviews?status=` | 待确认/完成/失效队列 | 200 |
| `POST /api/reviews/{id}/confirm` | 确认进入完成列表 | 200；`409 source_object_deleted` |
| `POST /api/reviews/{id}/reject` | 驳回 | 200 |
| `GET /api/evidence?ruleId=` | 版本化失败证据日志 | 200 |
| `GET /api/cells` | 最新缓存单元格 | 200 |

错误统一为 `{"ok":false,"error":{"code":"...","message":"...","details":{...}}}`，
核心代码：`cycle_blocked`、`stale_task_identity`、`source_object_deleted`、
`not_found`、`bad_request`、`conflict`。

## 七项不变量场景

1. **循环依赖阻止演练**：`rc_a↔rc_b` 保存成功，`POST /api/rehearsals` 返回
   `409 cycle_blocked`，环路径 `[rc_a rc_b rc_a]`。
2. **关闭规则增量重算**：全量 7×14=98 格后关闭 `r_phone_bad`，受影响闭包
   `[r_phone_bad r_phone_escalate]`，`recomputed=28 preserved=70`，联动冲突标记
   为真，无关 70 格逐格不变。
3. **修复后旧证据保留**：`r_phone_bad` v1 产生 2 条证据，修复升 v2 后再演练，
   总计 40 条证据（`phoneV1=2 phoneV2=2`），v1 快照（旧正则）原样保留。
4. **新增样例不覆盖预期**：同 ID 导入携带冲突预期被忽略，`preserved=[r_name_empty]`；
   显式 `SetExpected` 才能更新。
5. **删除对象阻断完成**：演练生成 `rv-...` 待确认项，删除其原始对象后确认返回
   `409 source_object_deleted`，完成列表为空。
6. **检查点身份换新**：T1 演练后创建并恢复检查点，T1 变 `stale`；用 T1 再次执行
   返回 `409 stale_task_identity`；全新执行得到 `gen=1` 的 T2。
7. **规则与样例分开保存**：数据目录下 `rules.json` 与 `samples.json` 独立存在、
   内容互不混杂，重开目录可重载。

边界用例覆盖数值闭区间（0/120/121/-1）、非数值类型错误、手机号/邮箱正则边界、
空值与空白、rune 长度 50/51、枚举精确匹配与依赖链联动。
