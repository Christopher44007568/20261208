# 20261208

Repository initialized for 20261208.

## 地区电话输入格式化器

一个多地区电话号码输入器，前端组件与本地 Go API 共用同一套格式化语义，
覆盖国家前缀、分组、粘贴、退格、光标中间编辑、地区切换与未知规则回退。

### 行为约定

- **国家前缀**：识别并剥离国际拨号前缀（如 `+86`）或国内长途前缀（如 `0`），
  再按地区规则重新渲染为 `+CC ...` 国际格式。
- **分组与光标**：所有编辑（键入、粘贴、退格、Delete、中间插入）都走同一个
  `formatEdit` 管线，按“光标前数字个数”映射新光标，保证一致格式与光标位置。
- **退格**：在固定前缀或分组空格上退格时删除前一个国内数字，而不是只吞掉空格。
- **地区切换**：可转换的国内数字始终保留；若会替换国家前缀，先弹出确认条，
  用户确认后才切换，取消则维持原地区——绝不静默丢弃已输入号码。
- **未知规则保守回退**：不臆造国家码或分隔符，仅保留纯数字并施加 E.164 的
  15 位上限，响应中 `known=false`。
- **清空与零值分离**：请求里缺省的 `caret` 序列化为 `null`（Go 端为 `*int`，
  JS 端为 `undefined`），显式 `caret: 0` 原样保留，二者永不混淆。
- **差异来源与未处理位置**：每次结果带 `source`（type/paste/backspace/...）、
  `droppedChars`、`insertedChars` 和 `unprocessed`（原始文本中未被消费的下标）。

### 接口三种状态

本地 API（`internal/api`）支持 `online` / `offline` / `timeout`：

- `POST /api/format`：可通过请求头 `X-Formatter-Mode` 单次指定，或
  `POST /api/mode` 全局切换；离线返回 `503`，超时阻塞直到客户端取消。
- `GET /api/health`、`GET /api/regions`：状态与内置地区规则。
- 前端 `RemoteFormatter` 用 `AbortController` 取消任务；取消/超时后任务记录
  （来源、原始输入、错误类型）保留在 `formatter.jobs`，界面继续展示差异来源
  与本地引擎计算出的未处理位置。

### 目录

- `internal/rules`：地区规则表与未知地区回退（Go）。
- `internal/engine`：确定性格式化引擎、光标映射、LCS 差异、未处理位置（Go）。
- `internal/api`：HTTP 服务与三种接口状态（Go）。
- `web/engine.js`、`web/rules.js`：与 Go 语义一致的离线引擎。
- `web/formatter-client.js`：可取消、可切换状态的 API 客户端。
- `web/app.js`、`web/index.html`：输入组件、确认条与任务面板。

### 运行与测试

```bash
go test ./...                                  # Go 单元 + API 测试
go build -o phoneinput . && PHONEINPUT_ADDR=127.0.0.1:8080 ./phoneinput
(cd web && node --test '**/*.test.js')         # 引擎 / 客户端 / 组件测试
```

启动后打开 `http://127.0.0.1:8080/`，用“接口状态”下拉框切换成功/离线/超时，
在超时状态下可在任务面板点击“取消”，观察保留下来的来源与未处理位置。
