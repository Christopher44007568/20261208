# 页面状态快照对比器

一个纯原生前端 + Go 响应服务的本地模块：捕获页面的路由、筛选、展开项和表单草稿（外加滚动位置），
对两份快照做字段级差异对比；恢复时只打开只读副本、先预览影响再按字段应用，
损坏快照逐字段定位并单独隔离，恢复不会覆盖拍摄后的当前自定义值。

Go 服务同时承担“页面状态快照对比模块”的本地联调：对对比器重复返回同一份固定测试响应，
重新执行对比前先确认版本没有变化，联调任务可以独立取消。

## 需求与实现对应

| 题目要求 | 实现位置与行为 |
| --- | --- |
| 捕获路由、筛选、展开项、表单草稿 | `web/js/demo-page.js` 把真实 DOM 交互同步为 `PageState`；`web/js/core.js` 定义 14 个契约字段；`#btn-capture` 拍摄入库 |
| 显示两次快照差异 | `web/js/diff.js` 字段级 diff（含展开项新增/移除集合）；`web/js/diff-panel.js` 渲染差异表、分类过滤与计数；Go 侧同构实现见 `internal/snapcmp/diff.go` |
| 恢复到只读副本，不得直接覆盖当前页面 | `web/js/readonly.js` 把快照渲染成全部禁用控件的同构副本（`#readonly-modal`）；快照记录不可变，没有任何整单写回路径 |
| 损坏快照定位到具体字段 | `internal/snapcmp/schema.go` 与 `web/js/core.js` 逐字段校验，问题路径精确到 `formDraft.quantity`、`expanded[1]`、`route.query.tab`；导入弹窗与 `#quarantine-list` 按路径展示 |
| 应用字段前预览影响 | `web/js/restore.js` 必须先点“预览影响”生成 `#impact-list`，“确认应用”按钮才启用；应用只写勾选字段 |
| 损坏字段单独隔离 | 损坏字段复选框禁用、带“损坏·已隔离”标记，进入恢复隔离区；清洗状态回退默认值，合法字段照常对比 |
| 恢复不覆盖当前自定义值 | `demo-page.js` 维护按字段的用户编辑序号 `pathEditSeq`，快照记录 `captureSeq`；拍摄后被手动改过的字段默认不勾选并标“当前自定义值·默认保留”，显式勾选才覆盖（端到端已验证） |
| 多个快照选择与滚动位置分别保存 | `localStorage` 三个键：`snapcmp.snapshots.v1`（快照）、`snapcmp.selection.v1`（A/B 与多选）、`snapcmp.scroll.v1`（按 `readonly:<快照id>` 等键保存滚动）；快照内另存捕获时的 `state.scroll` |
| Go 服务重复返回同一测试响应 | `GET /api/integration/test-response` 返回预序列化的固定字节（含一对固定快照），Go 测试与浏览器测试都校验多次响应字节一致 |
| 可独立取消 | `POST /api/integration/runs` 创建带 context 的任务，`POST /api/integration/runs/{id}/cancel` 独立取消；前端 `AbortController` 可取消延迟请求；取消不触碰快照选择 |
| 重新执行前确认版本未变化 | `GET /api/integration/version` + 客户端重跑预检；`POST /api/integration/compare` 与创建任务携带 `baseVersion`，不一致返回 `409 version_conflict`；任务执行中再校验一次 |

## 目录结构

```
cmd/server/main.go            服务入口：flags/环境变量、go:embed 静态资源、优雅退出
internal/snapcmp/types.go     数据模型、字段契约、固定测试响应
internal/snapcmp/schema.go    逐字段校验与损坏路径定位、清洗
internal/snapcmp/diff.go      字段级差异引擎
internal/snapcmp/integration.go 版本号、固定响应、可取消任务
internal/snapcmp/handlers.go  HTTP 路由与处理器
internal/snapcmp/*_test.go    Go 单元/HTTP 测试（go test ./...）
web/index.html                单页结构与全部模态
web/styles.css                样式
web/assets.go                 go:embed web 资源
web/js/core.js                前端契约/校验/格式化/存储（Node 可测）
web/js/diff.js                前端差异引擎与内置样例
web/js/store.js               快照仓库与选择/滚动持久化
web/js/orders.js              演示订单数据与表格模板
web/js/demo-page.js           被测订单工作台控制器（采集与受控回填）
web/js/readonly.js            只读副本模态
web/js/restore.js             恢复勾选/预览/应用流程
web/js/diff-panel.js          差异面板
web/js/snapshot-panel.js      快照库/隔离区/导入
web/js/integration.js         Go 联调客户端（版本守卫与取消）
web/js/app.js                 装配与 window.SnapComp 接口
web/js/core.test.mjs          node --test 纯逻辑测试
e2e/smoke.mjs                 49 项完整 Playwright 流程（含导入弹窗）
e2e/integration-smoke.mjs     11 项联调专项
scripts/e2e.sh                一键跑全部测试、构建、契约与浏览器冒烟
```

## 运行

```sh
go test ./...                          # Go 领域与 HTTP 测试
node --test web/js/core.test.mjs       # 前端纯逻辑测试（Node 18+）
go run ./cmd/server                    # 默认 http://127.0.0.1:18044（任务专属端口，避开 8080 占用）
# 可选：-addr 127.0.0.1:8080 或 ADDR=127.0.0.1:8080
# 可选：-web /path/to/web 或 WEB_DIR=/path/to/web（默认用编译进二进制的 web/）
```

浏览器打开 `http://127.0.0.1:18044`。页面左栏是被捕获的订单工作台，右栏是快照对比模块。

一键验证（需要本机有缓存的 Chromium 与 playwright-core；没有时只跑 Go/Node/HTTP 部分）：

```sh
PORT=18046 bash scripts/e2e.sh
# 或先起服务再单独跑：
BASE_URL=http://127.0.0.1:18044 node e2e/smoke.mjs
BASE_URL=http://127.0.0.1:18044 node e2e/integration-smoke.mjs
```

本仓库在交付环境中已实测：`go test ./...` 通过、`node --test` 7 项通过、
`scripts/e2e.sh` 全绿，浏览器端到端 49 + 11 项检查全部通过且无页面异常。
## HTTP API

所有响应都是 JSON，静态前端由同一个 Go 服务提供。

- `GET /api/healthz` → `{"status":"ok","service":"snapcmp"}`
- `GET /api/integration/version` → `{"version":"snapcmp-fixture-v1"}`
- `POST /api/integration/version/bump` → 推进到 `snapcmp-fixture-v2`（联调控制，模拟后端变化）
- `POST /api/integration/version/reset` → 重置回 `snapcmp-fixture-v1`
- `GET /api/integration/test-response[?delay_ms=N]` → 固定测试响应字节，每次相同；`delay_ms` 支持等待与客户端取消
- `POST /api/integration/compare`，body `{"baseVersion":"..."}` → `{status:"ok",version,result:{changes}}`；基线过期返回 `409 version_conflict`
- `POST /api/integration/runs`，body `{"baseVersion":"..."}` → `201` 与任务 DTO（分阶段进度）
- `GET /api/integration/runs/{id}` → 任务状态 `running/succeeded/canceled/conflict/failed`、进度与结果
- `POST /api/integration/runs/{id}/cancel` → 独立取消该任务，幂等
- `POST /api/snapshots/validate` → `{ok,state,issues:[{path,code,message}],corruptPaths}`；`?strict=1` 损坏返回 422；JSON 语法错误返回 400，路径为 `$`
- `POST /api/diff`，body `{"base":<文档>,"head":<文档>}` → 字段级差异与两侧校验结果

损坏字段路径规则：叶子用点分路径（`filters.status`、`formDraft.quantity`），数组元素用下标（`expanded[1]`），映射值用键（`route.query.tab`）。

## 推荐操作路径

1. 在左栏改动路由标签、筛选、展开行、表单草稿或列表滚动，点“拍摄当前状态快照”。第一份自动设为 A，第二份自动设为 B，差异表立即给出字段级对比。
2. 在快照库用“设为 A / 设为 B”或勾选多份后“对比勾选快照”；A/B 与多选在刷新后恢复。
3. 点某份快照的“只读副本”，查看全部控件禁用的同构页面副本；副本滚动位置按快照分别记忆。
4. 点“恢复…”打开字段清单：拍摄后被手动改过的当前自定义字段默认不勾并标注保护，损坏字段禁用隔离；点“预览影响”查看“当前值 → 应用后值”，确认后才写回勾选字段。
5. 点“载入损坏样例”或“导入快照 JSON”（支持文件选择）查看逐字段定位与隔离区；导入可先“校验字段”再“导入并隔离损坏字段”。
6. 在 Go 联调面板点“执行联调对比”：服务返回固定响应、计算差异并把固定对载入对比器；点“模拟版本变化”后再执行会被版本确认拦截，需显式确认才按新版本重跑；“取消联调任务”只取消该次任务。

## 自动化钩子

页面暴露 `window.SnapComp`：`capture()`、`listSnapshots()`、`selectPair(aId,bId)`、`compare()`、`importJSON(text)`、`loadCorruptSample()`、`loadDemoPair()`、`openReadonly(id)`、`openRestore(id)`、`integration`、`resetAll()`。关键元素带 `data-testid`：`capture-btn`、`snapshot-list`、`snapshot-row`、`select-a`、`select-b`、`compare-btn`、`diff-table-body`、`diff-row`、`quarantine-list`、`quarantine-item`、`readonly-modal`、`restore-modal`、`preview-impact-btn`、`apply-restore-btn`、`impact-list`、`integ-run`、`integ-cancel`、`integ-conflict`、`integ-confirm-rerun`、`integ-status`、`integ-log`、`import-text`、`import-file`。

浏览器验证用缓存的 Playwright Chromium 驱动 `e2e/*.mjs`，可用 `BASE_URL`、`CHROME_PATH` 覆盖。

## 设计取舍

前端与 Go 各有一份同构的校验/差异规则：前端保证即时交互与离线可用，Go 服务提供可被脚本直接调用的权威契约和 `go test` 覆盖。用户快照保存在浏览器 `localStorage`；Go 服务不持久化用户快照，只持有联调版本号与运行中的任务，联调脚本可随时 `POST /api/integration/version/reset` 回到确定的初始版本。
