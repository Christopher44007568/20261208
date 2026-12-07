# 事件监听归属审计器 — 实现说明

本项目在空仓库基础上新增，未修改原有 `README.md` 与 `artifacts/`。

## 目录

- `browser/`：无依赖 ESM 审计库与运行时插桩，Node 内置测试运行器。
- `service/`：Go 本地 HTTP 服务，约定字段入库、去重与队列管理。
- `docs/CONTRACT.md`：两侧共享的字段契约与失败语义。

## 需求映射

| 需求 | 实现位置 |
| --- | --- |
| 跟踪 window/document/元素/Worker 注册位置与卸载状态 | `browser/src/auditor.js`, `instrument.js` |
| 定位未清理监听器、重跑卸载场景 | `auditor.rerunTask` / `verifyTask`，`reports.findUncleaned` |
| 重复挂载/重跑不重复诊断 | `attributionKey` upsert（`schema.js` + Go `store.Ingest`） |
| 按注册位置、任务、卸载阶段归属 | `attributionKey = task::phase::target::event::siteHash` |
| 清理后复测；其他实例仍在用则保留 | `registry.js` 引用计数，`retained` 状态 |
| Worker 销毁后旧事件不进入当前记录 | `epochs.js` 代际校验，stale 队列 |
| 旧数据依赖不满足转可恢复队列 | `importer.js`、Go `/recoverable`、`/enqueue` |
| 缺数据不伪造成功值 | `errors.js` 校验失败入 invalid；Go `validateDiagnostic` |
| Go 服务输出约定字段且不影响草稿 | `service/`，仅写 `AUDIT_SNAPSHOT_PATH` |

## 验证

```bash
(cd browser && node --test)
(cd service && go test ./... -count=1)
# 端到端
(cd service && go run . &)
(cd browser && AUDIT_SERVICE_URL=http://127.0.0.1:8787 node e2e-demo.js)
```
