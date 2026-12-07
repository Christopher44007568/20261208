# 双向标点插入规则器

面向阿拉伯文与拉丁文混排的本地标点规则器。用户可以选择括号、逗号和引号的样式与方向，实时查看双向显示效果，并随时撤销到插入前的精确文本。

## 运行

```bash
go run ./cmd/server
```

默认监听 `http://127.0.0.1:8787`，可用 `-addr` 或 `BIDI_ADDR` 修改：

```bash
go run ./cmd/server -addr 127.0.0.1:9000
```

浏览器打开页面即可使用。静态前端通过 `go:embed` 内嵌在同一个二进制中，无需额外进程。

## 规则与语义保证

- 插入的隔离符使用 Unicode 双向隔离控制字符：`LRI`、`RLI`、`FSI`、`PDI`。
- 每次应用规则都返回完整的前后快照。撤销时校验当前文本，再用快照恢复，因此原始字符逐字节还原。
- 重复应用同一规则时，引擎会识别完全一致的包装、旧坐标命中的既有包装，以及落在既有包装内的选区，统一跳过，不重复累积隔离符。
- 已隔离内容作为“被跳过内容”记录在结果与撤销快照中；撤销后仍完整可恢复。
- 复制接口与前端复制按钮都会移除全部双向格式控制字符，按逻辑（语义）顺序输出。
- 段落方向 `LTR` / `RTL` 仅是显示属性，不写入或改写正文。

## HTTP 接口

### 应用标点规则

```http
POST /api/v1/rules/apply
Content-Type: application/json

{
  "text": "عربي Latin عربي",
  "start": 5,
  "end": 10,
  "rule": { "kind": "bracket", "bracket": "()", "direction": "ltr" }
}
```

`start` / `end` 是按 Unicode 码点（rune）计的半开区间。`kind` 支持：

- `bracket`：`bracket` 可选 `() [] {} （） 「」 ﴿﴾`。
- `comma`：`comma` 可选 `,`（拉丁）或 `،`（阿拉伯）。
- `quote`：`quote` 可选 `curly`、`guillemet`、`straight`、`arabic`。

`direction` 可选 `auto`、`ltr`、`rtl`。返回 `text`（含隔离符的逻辑文本）、`copyText`（已剥离控制符）、`added`、`skipped`、`controlCount` 和 `undo` 快照。

### 撤销

```http
POST /api/v1/rules/undo
Content-Type: application/json

{ "text": "<当前文本>", "undo": <上一步返回的 undo> }
```

当前文本与快照的 `after` 不一致时返回 `409 Conflict`，避免陈旧撤销破坏新编辑。

### 按业务键读取模拟记录

```http
GET /api/v1/records/{businessKey}
```

同一业务键始终返回相同的稳定记录。服务支持本地重试演示：

```http
GET /api/v1/records/demo?attempt=1&failAttempts=2   # 503 + Retry-After
GET /api/v1/records/demo?attempt=2&failAttempts=2   # 200，同一业务键
```

前端记录面板内置“模拟上游首次失败”，首次读取失败后点击“重试”即可恢复。

## 测试

```bash
go test ./...
gofmt -l .
go vet ./...
```

测试覆盖规则插入、重复清理、嵌套撤销、旧坐标幂等、语义复制、记录幂等和本地重试。
