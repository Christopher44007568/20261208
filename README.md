# 20261208

# 焦点路径调试器（fpdebug）

面向键盘可达性的焦点路径调试器：实时显示 **Tab 顺序、返回栈、弹层焦点边界、隐藏/不可达控件**，
页面动态变化后自动重算路径并保留当前节点；不可达元素给出**具体原因**和**替代入口**。
分析与回放由 Go 响应服务承担，**每个并发请求拥有独立响应**，可字节级回放并对两份响应做
**可溯源差异比较**，从每条差异都能回到对应的变更源或并发响应。

## 架构

```
浏览器 (web/)                         Go 服务 (cmd/fpdebug, internal/)
─────────────                         ────────────────────────────────
collect.js  采集 DOM/焦点/弹层状态  ──► POST /api/focus/analyze ──► analyzer 纯函数计算
app.js      MutationObserver 重算                              ──► store 独立记录响应
render.js   渲染 Tab 顺序/原因/替代入口   GET /api/focus/replay ◄── 字节级回放
actions.js  固定节点/弹层陷阱/差异       POST /api/focus/diff  ◄── diff 差异+来源回溯
```

- `internal/model`：请求/响应数据模型与阻断原因码。
- `internal/analyzer`：纯函数分析引擎（Tab 序列、可达性、具体原因、替代入口、弹层边界、路径链、锚点）。
- `internal/store`：带锁的响应记录存储，每次请求一条独立记录，回放返回原始字节。
- `internal/diff`：对比两份响应，输出分组、严重级别和带来源（changeId/recordId/requestId）的差异条目。
- `internal/server`：HTTP 路由与静态资源托管。
- `internal/sim`：7 个可复现调试场景 + 24 路并发压力，生成验证报告。

## 运行

```bash
# 启动服务（默认 :8080，端口被占用时用 -addr 指定空闲端口）
go run ./cmd/fpdebug serve -addr :28080
# 浏览器打开 http://localhost:28080/

# 运行并发/回放/差异验证，报告写入 artifacts/focus-debug-report.json
go run ./cmd/fpdebug sim

# 单元测试与前端冒烟测试
go test ./...
node web/smoke-test.js
```

## HTTP 接口

- `POST /api/focus/analyze`：请求体携带节点快照、弹层、返回栈、变更记录；响应头 `X-Fpdebug-Record-Id`
  是该请求的独立记录 ID，响应体是确定的分析结果。
- `GET /api/focus/replay?recordId=...`（或 `requestId=...`）：返回与首次完全一致的字节。
- `GET /api/focus/records`：列出全部独立响应记录。
- `POST /api/focus/diff`：入参 `{recordA, recordB}`，返回差异条目，每条都带可回溯 `source`。

## 阻断原因与替代入口

分析器对不可达控件给出确定性的具体原因，例如：

- `hidden-attr`：「标签」或其祖先带有 hidden 属性，浏览器不会将其纳入焦点序列。
- `overlay-trap`：「搜索任务」在活动弹层「新建任务」的焦点边界之外。
- `control-disabled`：「提交创建」带有 disabled 属性，禁用控件不响应焦点与输入。
- `node-removed`：节点已从 DOM 移除，需要先重新创建。

每个原因附带可执行的替代入口（展开开关、关闭弹层、补全必填项、脚本聚焦、重新创建节点等），
包含分步操作说明。

## 需求映射

- Tab 顺序/返回栈/弹层限制/隐藏控件：`analyzer` 计算，`render.js` 分区展示。
- 动态变化后重算并保留当前节点：`MutationObserver` 触发重新分析；固定节点后 `keepPinnedFocus`
  保证其他更新不抢焦点。
- 关闭面板恢复原页面路径：`closePanel` 复位调试状态并把焦点还原到打开前的元素。
- 并发请求独立响应、便于回放：`store` 每请求一条记录，回放字节级一致（见 sim 报告 `replayExact`）。
- 差异可回到每个差异源：`diff` 为每条条目附带变更记录或并发响应来源，报告校验 `traceableRatio=1`。
