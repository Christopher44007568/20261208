# CSS 层叠冲突检查器（CSS Cascade Conflict Checker）

一个本地运行的 CSS 层叠冲突诊断工作台：Go 标准库实现本地 API 与级联分析引擎，零依赖原生 HTML/CSS/JS 前端。
它把「选择器优先级（specificity）、层叠层（`@layer`）、继承来源（inheritance）」三条判定轴显式展示出来，
支持编辑规则后重算受影响元素、资源/隐藏元素闸门、选中元素切换重启测量、恢复原样式清空诊断缓存，
以及后台样式变化进入冲突时的依赖边界定位，并提供轮次差异 API 用于第二轮复现后的差异定位。

## 快速开始

```bash
# 仅需 Go 1.23+（无第三方依赖，无需 go mod download）
go run .
# 打开 http://127.0.0.1:18045
```

也可以构建后运行：

```bash
go build -o cascade-checker .
./cascade-checker -addr 127.0.0.1:18045
```

端口/地址可通过 `-addr` 参数、`CASCADE_ADDR` 环境变量或 `PORT` 环境变量覆盖（默认 `127.0.0.1:18045`）。
服务启动后会在日志打印监听地址；`GET /` 返回工作台页面，`/app.js`、`/styles.css` 由 Go `embed` 内嵌提供。

## 自动化验证

```bash
go test ./...          # 引擎语义 + HTTP API 测试（优先级/层/继承/资源闸门/隐藏/差异/缓存/边界）
go vet ./...

# 可选：Playwright 端到端 39 项行为检查（先启动服务）
node web/e2e/smoke.cjs
# 可使用 BASE_URL、CHROME、SHOT_DIR、PLAYWRIGHT_MODULE 环境变量覆盖
```

E2E 覆盖：初始 9 个活跃冲突、四条决胜轴、继承链、隐藏跳过、字体/组件未加载抑制与加载后激活、
选中切换测量纪元、规则修改后受影响元素与预览高亮、恢复原样式清空缓存、后台变化依赖边界、无 JS 报错。
截图输出到 `/tmp/0045-e2e/`。

## 需求与实现映射

| 需求 | 实现位置与可观察行为 |
| --- | --- |
| 展示选择器优先级 | 每个候选输出 `specificity`（ID-类-类型，inline 单独标记）与 7 维排序键；层叠链按胜负排序并显示「优先级 1-2-0」芯片 |
| 展示层叠层 | 解析 `@layer a,b,c` 与 `@layer x{}`；普通声明「未分层 > 分层、晚层 > 早层」，`!important` 层序反转；冲突标注 `layer` 轴 |
| 展示继承来源 | 无直接声明时沿祖先链追溯，输出 `inheritance.chain`、声明规则与取值；如 `.card__tagline` 的 color 继承 `.card` 的 `#374151` |
| Go 本地 API（第二轮差异定位） | `GET /api/scene`、`POST /api/analyze`、`POST /api/reset`、`POST /api/diff`；`/api/diff` 对比任意两轮输入的受影响元素/冲突增减/边界 |
| 修改规则后看到受影响元素 | 编辑器应用后重算，`affected.elements` 给出每个元素的属性前后值与冲突增减；预览中受影响元素琥珀色虚线高亮，左侧/树/面板均可点击定位 |
| 未加载字体/组件不虚报 | 资源清单含 `res-font-cascade`（默认未加载）与 `res-badge-kit`（组件样式表默认不参与解析）；相关对决进入 `suppressed` 与「已跳过」区，不计入活跃冲突；切换加载后立即激活 |
| 未加载资源与隐藏元素不产生虚假冲突 | `hidden` 属性 / `display:none` / 祖先隐藏 / `visibility:hidden` 的节点聚合到 `skipped`，其冲突不进列表 |
| 选中元素变化重启测量 | 每次选中变化 `epoch+1`，顶部 `测量 #N · X ms` 重启；请求带纪元与序号，过期响应被丢弃；耗时含服务端分阶段计时与客户端测量 |
| 恢复原样式清除诊断缓存 | `POST /api/reset` 清空版本键诊断缓存并返回清除计数，前端还原编辑器/资源/选中并归零缓存统计 |
| 后台变化进入冲突定位依赖边界 | 「模拟后台变化」注入 `bg-hero-v2` 规则，`BuildBoundary` 输出事件→注入规则→进入的冲突→元素/属性→竞争规则/层/资源的分层图与边，预览紫色高亮边界元素 |

## 本地 API

所有响应均为 JSON；分析请求体最大 2 MiB。

### `GET /api/health`
健康检查，返回服务名与版本。

### `GET /api/scene`
返回固定演示场景（DOM 树、中文标签、层声明、种子 CSS、资源清单、后台事件、渲染好的 `domHtml`）
以及基于原始样式与默认资源状态的基线报告 `report`。

### `POST /api/analyze`
```json
{
  "css": "/* 编辑器中的完整 CSS（可省略，省略则用种子样式） */",
  "resources": { "res-font-cascade": false, "res-badge-kit": false },
  "background": null,
  "selectedId": "card-title",
  "epoch": 3,
  "requestId": "optional"
}
```
`background` 可传场景 `backgroundEvents[0]` 的事件对象（含 `id/label/css/targetNodeId`）。
返回完整 `Report`：`layers`、`nodes`、`elements[].properties[]`（含排序候选、特异性、层、继承链）、
`conflicts[]`（活跃）、`suppressed[]`（资源闸门）、`skipped[]`（隐藏/未加载组件）、
`affected`（相对种子基线）、`boundary`（后台事件依赖边界）、`previewCss`（实际参与分析的 CSS，
前端用它注入预览，保证所见即所算）、`measurement` 与 `cache`。

诊断缓存按输入内容哈希为键；相同请求命中缓存并累加 `hits`。`POST /api/reset` 清空缓存。

### `POST /api/reset`
恢复原始种子样式、默认资源状态与默认选中；清空诊断缓存；返回 `cacheCleared={entries,hits,misses}`、
完整 `scene` 与基线 `report`。

### `POST /api/diff`（第二轮差异定位）
```json
{ "from": { "css": "原始 CSS", "resources": {} },
  "to":   { "css": "修改后 CSS", "resources": {}, "background": { "...": "..." } } }
```
返回 `affected`（受影响元素、属性前后值、冲突增删）、可选 `boundary` 与两侧 `cssHash`。

## 判定规则（与浏览器级联保持一致的简化实现）

对每个「元素 × 属性」收集直接声明候选（含 `style` 内联），按 7 维键降序排序：

1. `!important` 标记（重要声明整体优先；重要声明内层序反转）；
2. 层优先级：普通声明未分层最高，分层按 `@layer` 声明顺序后者胜；
3. 特异性四元组 `[inline, id, class/属性/伪类, 类型/伪元素]` 字典序；
4. 声明在样式表中的源码顺序（后者胜）。

胜负对手取值不同即形成冲突；`axis` 取胜负双方第一个分离的维度
（`important` / `layer` / `specificity` / `order`）。资源未加载的候选标记 `gated`，
相关冲突转入 `suppressed`；隐藏节点的潜在冲突聚合进 `skipped`。无直接声明的可继承属性
沿父链取最近声明者，生成继承链路。`var(--x, fallback)` 与 `url()`/字体引用会被解析并关联资源清单。

## 演示场景（默认数据）

一个中文产品卡片页 `#stage`：顶部 `.hero` 横幅、两张产品卡（`#card-pro` / `#card-free`）、
BadgeKit 自定义组件徽章、默认隐藏的 `#card-draft` 草稿。种子样式含四份层
`reset < base < components < utilities` 与一条未分层热修复 `hotfix-title-color`：

- `#card-title` 的 `color` 有 4 个候选：未分层热修复（默认胜出，`layer` 轴）、
  utilities 的 `.card__title.text-danger` 与 `#stage .card__title.text-danger`（同值，晚层压过 components）、
  components 的 `#stage .card .card__title`（特异性 1-2-0）。
- `.card__btn` 背景在 components 同层由更高特异性的 `.btn-primary` 胜出（`specificity` 轴）。
- `.card__eyebrow` 颜色由 utilities 的 `!important` 胜出（`important` 轴）。
- `.card__tagline` / `.hero__subtitle` 不设 `color`，分别继承 `.card` 的 `#374151` 与 `.hero` 的 `#ffffff`。
- `font-family` 对决引用默认未加载的 `CascadeSans`，默认抑制；加载字体后以 `layer` 轴激活。
- BadgeKit 组件样式表 `badge-kit.css` 默认不参与分析；加载后与 base 层页面徽章规则形成 `layer` 冲突。
- 「模拟后台变化」注入未分层的 `.hero { background: linear-gradient(...) }`，进入 `cf-hero-background`
  并生成依赖边界（根规则 `bg-hero-v2`、冲突、`hero` 元素、`background`/`box-shadow` 属性与竞争规则）。

## 目录结构

```
main.go                     # 入口：flag/环境变量、embed web、HTTP 服务
go.mod                      # 仅标准库，module cascadechecker
internal/
  cascade/                  # 领域引擎（无外部依赖）
    types.go                # 领域模型与报告结构
    selector.go             # 选择器解析、特异性、DOM 匹配（组合器/伪类/属性）
    parser.go               # CSS 解析（@layer/@font-face/@media、注释标记、!important）
    resolve.go              # var() 替换、资源引用提取、继承属性表
    engine.go               # 候选收集、7 维排序、可见性、报告装配
    reports.go              # 属性轨迹、继承链、冲突与决胜轴、跳过聚合
    diff.go                 # 轮次快照对比与受影响元素
    boundary.go             # 后台变化依赖边界图与分层
    cache.go                # 版本键诊断缓存
    scene.go                # 演示 DOM / 资源 / 后台事件 / HTML 渲染
    testdata/seed.css       # 可编辑种子样式（全部对决）
    testdata/badge-kit.css  # 资源闸门组件样式表
    *_test.go               # 引擎语义测试
  api/
    server.go               # HTTP 路由、JSON API、缓存与静态托管
    server_test.go          # API 测试（含静态资源）
web/
  index.html                # 三栏工作台结构与 data-testid 钩子
  styles.css                # 主题与预览布局
  app.js                    # 状态、API、渲染、测量纪元与交互
  e2e/smoke.cjs             # Playwright 39 项行为验收
```

## 说明

- 本工具的级联引擎是面向诊断的确定性实现，用于解释与定位差异；浏览器预览使用同一份 `previewCss`
  注入真实 DOM，可与引擎结论互相印证。
- 所有数据均在本机处理，不访问网络；字体 404 仅来自场景中刻意缺失的 `CascadeSans.woff2`，
  用于验证资源闸门，不影响任何诊断结论。
