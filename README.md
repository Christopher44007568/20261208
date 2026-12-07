# ChronoLab · 多语言相对时间编辑器

一个由 Go 计算引擎驱动的多语言相对时间实验台。它把基准时间、目标时间和 locale 放在同一界面中，实时比较刚刚、分钟、小时、日期与未来时间，并明确展示复数类别、回退原因和缺失数据。

## 运行

```bash
go run .
# 或
npm start
```

打开 <http://localhost:3000>。端口可通过 `PORT=8080 go run .` 修改。

```bash
go test ./...
go run ./cmd/reltime-sim -out artifacts/sim-output.json
```

## 核心行为

- **边界同步重算**：`-59s` 为刚刚，`-60s` 进入分钟；`-3599s` 为 59 分钟，`-3600s` 为 1 小时；`-86399s` 为 23 小时，`-86400s` 为昨天。
- **复数类别同步重算**：英语 `one/other`、俄语 `one/few/many`、阿拉伯语 `zero/one/two/few/many/other` 均按数量重新选择词形。
- **基准时间独立**：切换基准时间只触发重算，不修改任何 locale 的启用配置。
- **未来方向安全**：正偏移始终为 `future`，并使用各语言的未来句式，不能显示成过去。
- **明确回退**：缺少复数词形时回退到 `other` 并输出 `missing_plural_form`；未知规则回退到 `en-US` 并输出 `unknown_plural_rule`。
- **缺数据不伪造**：`qq-QQ` 返回 `status=missing_data`、`text=null` 和 `LOCALE_DATA_MISSING`，界面进入待处理区。
- **刷新一致**：基准时间、目标时间和 locale 配置写入 `localStorage`，刷新后按原始时间重新调用 Go 引擎，结果稳定一致。
- **取消任务处理**：逐语言检查任务可取消；未完成或缺少依赖的 locale 进入待处理区，不保留旧成功表达。
- **检查点先核对**：检查点带请求版本；恢复旧检查点前先显示基准、目标、locale 和版本差异，确认后才应用。

## Go 模拟器契约

`reltime.sim/v1` 的顶层字段：

| 字段 | 含义 |
| --- | --- |
| `contract` / `schemaVersion` | `reltime.sim/v1` / `1` |
| `tool` | `multilingual-relative-time-simulator (go)` |
| `referenceTime` / `timezone` | 基准时间与 IANA 时区 |
| `cases` | 573 个 headline、boundary、data-gap 用例 |
| `sweeps` | 每种 locale 的边界行和 `bucket_change`、`category_change`、`direction_change` 事件 |
| `checks` | 13 项自动核对，含边界、复数、回退、缺数据、刷新与基准变化 |
| `summary` | 用例、回退、缺数据、事件和检查计数 |

每个案例包含 `status`、`locale`、`deltaSeconds`、`direction`、`bucket`、`count`、`pluralCategory`、`text`、`dateText`、`boundary`、可选 `fallback` 或 `error`。可运行 `npm run simulate` 生成 `artifacts/sim-output.json`。

## API

- `GET /api/meta`：引擎版本和已注册 locale。
- `POST /api/evaluate`：输入 `referenceTime`、`targetTime`、`timezone`、`locales`，返回逐语言结果和请求版本。
- `GET /api/simulate`：返回完整 Go 模拟器报告。
- `GET /api/health`：服务健康检查。

## 代码结构

```text
main.go                    HTTP 服务与静态资源嵌入
cmd/reltime-sim/           模拟器 CLI
internal/reltime/          时钟桶、复数规则、locale 数据、回退与检查
web/                       编辑器界面
artifacts/sim-output.json  Go 生成的契约快照
```
