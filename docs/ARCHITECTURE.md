# 多语言字号行高适配器 — 架构说明

## 目标

为拉丁文、阿拉伯文、东亚文字提供彼此独立的字号、行高、可读行宽比例，
在长段落中实时预览，并保证：

- 切换语言不引发布局跳动；
- 超宽 / 溢出能定位到具体字段；
- 打印样式与屏幕共用同一套规则；
- 本地联调由 Go 响应服务承担，健康态可切换、失败可本地重试；
- 恢复默认只重置目标语言；
- 从旧版本恢复时，差异清单关联来源字段并保留未处理项。

## 目录结构

```
cmd/server/main.go            Go 服务入口
internal/config/              排版模型、默认比例、字段校验
internal/store/               线程安全的内存配置与健康态
internal/migrate/             旧版本恢复与差异清单
internal/server/              HTTP 路由与处理器（含集成测试）
web/index.html                预览页面
web/css/styles.css            固定舞台、RTL、打印样式
web/js/typography.js          纯排版测量与字段级诊断（无 DOM 依赖）
web/js/api-client.js          带指数退避重试的本地服务客户端
web/js/state.js               每语言独立的前端状态
web/js/app.js                 UI 装配与重新测量
web/data/content.js           三语长段落与旧版本样例
web/test/                     Node 内置测试运行器用例
```

## 布局不跳动的实现

`web/css/styles.css` 中的 `.preview-stage` 拥有固定宽高，三种语言的面板
都绝对定位在同一舞台内，切换时仅改变 `hidden`，外层尺寸不变。
排版值通过 CSS 自定义属性（`--typo-font-size` 等）下发，段落容器以
`max-width: var(--typo-measure)` 限制可读行宽，内容自动换行而非撑宽页面。

## 字段级溢出诊断

`typography.js` 的 `measure` 先按文字系统折算 ch → px：

- 拉丁文：1ch ≈ 0.5em
- 阿拉伯文：1ch ≈ 0.6em
- 东亚文字：1ch ≈ 1em

`diagnoseFields` 与 `detectElementOverflow` 把每条超宽 / 横纵溢出关联到
`script.field`（如 `east_asian.readableWidthCh`），并给出测量值、上限与
超出像素数，UI 直接展示具体字段而不是泛化警告。

## 打印规则

`@media print` 复用屏幕侧的同一组 CSS 变量与 `--typo-measure`，仅隐藏
控制面板，因此打印出来的字号、行高、行宽与预览完全一致。

## Go 服务接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康态；down 时返回 503 |
| PUT | `/api/health` | 切换 `ok` / `down` |
| GET | `/api/config` | 全部文字系统配置 |
| PUT | `/api/config` | 整体替换（严格校验） |
| GET/PUT | `/api/config/{script}` | 单语言读取 / 修改 |
| POST | `/api/config/{script}/reset` | 仅重置目标语言默认值 |
| POST | `/api/migrate/restore` | 旧版本恢复，返回差异清单 |

健康态为 down 时，除健康态接口外的接口统一返回 503，前端按指数退避
（默认 4 次、200ms 起、上限 2s）在本地重试。

## 旧版本恢复差异清单

`internal/migrate` 维护旧字段路径到新字段的映射（如 `latin.font_size` →
`latin.fontSizePx`）。响应中：

- `diffs`：每条含目标字段、来源 `source`、旧值、新值与是否应用；
  越界值回退默认并标记 `applied:false`；
- `unhandled`：无映射或无法解析的旧字段，记录来源、原值与原因。
