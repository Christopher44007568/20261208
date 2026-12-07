# ExportGuard — 离线 HTML 导出策略校验台

导出前强制策略校验：检查资源路径、链接目标、脚本残留和下载清单；
浏览器不支持某项能力时按既定方案安全降级；用户取消修正时绝不生成部分
导出包；修复后只重验受影响文件；导出目录与清单逐项一致；旧版策略结果
导入/重放时附来源、版本与失败分支；本地用 Go 构建的 Mock API 验证失败
重试与并发隔离。

## 目录结构

- `internal/mockapi` — Go Mock API：按 `(session, key)` 隔离的失败状态机、
  场景注册、会话重置与统计接口。
- `internal/retrier` — Go 通用指数退避重试器（可重试判定、耗尽错误、
  Context 取消）。
- `cmd/mockapi`、`cmd/serve` — Mock API 与静态页面服务两个入口。
- `web/js` — 零依赖策略引擎：路径/链接/脚本/清单四类规则、能力检测、
  不可变修复、增量重验、来源信封、ZIP 读写与原子导出闸门。
- `web/js/ui` — 浏览器校验界面（原生 ES Module，无构建步骤）。
- `web/test` — Node 内置 test runner 的引擎、来源、下载器、导出测试。
- `scripts/e2e-mock-retry.mjs` — 真实启动 Go Mock API 的端到端重试/隔离测试。
- `testdata` — 带问题样例、干净样例与旧版策略结果夹具。

## 快速开始

```bash
# 1. 全量验证（Go 单测 + Node 单测 + Go<->JS 端到端）
./scripts/run-tests.sh

# 2. 启动 Mock API（默认 127.0.0.1:8787）
go run ./cmd/mockapi -addr 127.0.0.1:8787

# 3. 启动校验界面
go run ./cmd/serve -addr 127.0.0.1:8080 -root .
# 浏览器打开 http://127.0.0.1:8080/web/index.html
```

## 策略与失败分支

每个发现项都带稳定的 `failureBranch`，例如 `root-absolute-reference`、
`missing-local-target`、`inline-script-block`、`manifest-hash-mismatch`、
`capability-degraded`。报告信封 `provenance` 记录来源、引擎版本、报告
Schema、失败分支集合；旧版 `offline-export-policy/0.x` 结果通过
`importLegacyResult` 迁移并保留 `legacyFormat`、`originVersion` 与原始
分支名，`replayResult` 生成可追溯的重放信封。

## 安全降级

能力检测（`web/js/capabilities.js`）对 SHA-256、目录选择器、ZIP 交付、
文件读取与 Fetch 分别给出降级行为：哈希降级为稳定指纹并降低清单置信度、
目录选择降级为文件夹输入、ZIP 不支持时禁用包下载仅允许目录导出、Fetch
不可用时禁用 Mock 集成但保留全本地校验。

## 导出闸门

`preparePackage` 在任何 I/O 之前完成：阻断错误检查 → 清单逐项一致性校验
（条目集合、大小、哈希）→ 内存 ZIP 组装 → 回读 ZIP 再校验。任一步失败
抛出 `ExportGateError`，浏览器下载不触发；目录写入失败会回滚已写文件，
因此不会留下部分导出包。
