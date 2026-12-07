# 音频参数过渡编排器（本地联调）

Go 提供本地服务，浏览器端基于 Web Audio 构建参数过渡编排，支持播放本地测试音时
连续调整增益、声像和低通频率，并可暂停、恢复、切换音源。

## 运行

```bash
make run          # 或 go run ./cmd/server -addr 127.0.0.1:8080
```

打开 http://127.0.0.1:8080 ，选择请求版本与处理模块场景，点击「连接并构建链路」。

## 测试

```bash
make test         # Go HTTP 单测 + Node 编排器单测
```

## Go 本地服务

- `GET /api/transitions?version=v1|v2`：返回与请求版本对应的过渡参数；缺版本或
  未知版本返回 400，错误体带 `code` 与可解释的中文 `message`。
- `GET /api/sources`：本地测试音源清单（WAV 由服务端实时合成，无外部资源）。
- `GET /api/processing-module?scenario=ok|fail_init|fail_manifest`：处理模块加载
  结果；失败场景携带原因，前端据此进入保守旁路模式。
- `GET /audio/src-a.wav`、`GET /audio/src-b.wav`：16-bit PCM 测试音。

## 关键行为

- 快速拖动：编排器以合并窗口只保留每个参数的最后一次目标，引擎取消在途自动化后
  单次平滑收敛，不追逐中间值。
- 暂存属主：每条暂存过渡记录所属音源对象；属主不匹配的条目在应用前直接丢弃。
- 暂停/恢复：暂停停止自动化并冻结暂存；恢复时从引擎当前参数重新锚定，不恢复旧曲线。
- 切源：取消上一路全部参数自动化、清空暂存并重置为新音源默认值，旧参数不会写入新音源。
- 模块失败：Worklet 加载或构造失败时切换原生节点保守旁路（受限增益/截止频率、更长
  斜坡），界面展示失败原因。

## 目录

- `cmd/server`：服务入口。
- `internal/server`：HTTP 处理、版本化配置、嵌入的前端资源与测试。
- `internal/tone`：PCM WAV 测试音合成。
- `internal/server/web/js`：`audio-engine`（音频图）、`orchestrator`（过渡编排）、
  `param-processor`（AudioWorklet）及 Node 单测。
