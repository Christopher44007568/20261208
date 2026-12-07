# 现代 CSS 颜色函数降级预览器

比较 `color-mix()`、相对颜色 `rgb(from ...)` 与静态回退的渲染结果，
在浅/深两套主题下分别校验文本、透明叠加与焦点轮廓的 WCAG 对比度，
并保证不支持现代语法或回退为空白时绝不渲染空白颜色。

## 运行

```bash
go run .
# 自定义端口
ADDR=:9000 go run .
```

打开 `http://localhost:8080/`。

## 测试

```bash
go test ./...                       # Mock API 场景与筛选
go test ./... -count=1
ADDR=:8100 go run . &              # 集成测试需要一个运行中的实例
node --test color.test.js features.test.js
```

## Mock API

- `GET /api/scenarios`：列出可切换场景。
- `GET /api/color-operations?scenario=&role=&kind=`：颜色函环节操作。

场景：

- `default`：常规操作集合，全部通过对比度门槛。
- `empty`：空结果样例（`results: []`），前端显示空状态而非空白颜色。
- `stress`：包含空白回退（op-901）与不可解析函数（op-902），用于验证
  错误标记与“写入正式主题”闸门。

## 需求如何落地

- 分层回退：`styles.css` 先声明静态颜色，再用 `@supports` 覆盖为现代函数；
  不支持的浏览器保留静态值，不存在未声明颜色。
- 来源可见：每张卡片显示生效来源（现代函数 / 静态回退 / 无可用颜色）
  与 `fallbackSource` 设计令牌路径。
- 独立校验：文本 4.5:1、透明叠加先 alpha 合成再按 4.5:1、
  焦点轮廓按非文本 3:1，三类结果分别展示（见 `web/color.js`）。
- 主题重算：切换主题后通过 CSS 自定义属性探针重新读取当前主题变量，
  重新计算所有对比度；正式主题仅在点击“写入”后更新。
- 写入闸门：任何硬错误（空白颜色）或对比度失败都会禁用写入按钮，
  预览失败不会修改正式主题。
- 过期响应守卫：每次请求递增 token 并中止上一请求；响应返回时
  `classifyResponse` 同时校验 token 与当前阶段，筛选再次变化或页面已离开
  颜色函环节时，响应被丢弃并计入忽略次数（见 `web/store.js`）。
- 空白即错误：`isBlankColor` 覆盖空串、纯空白与 nullish，命中后渲染
  斜纹错误块并锁定写入。
