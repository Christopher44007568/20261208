package cascade

import (
	_ "embed"
	"html"
	"strings"
)

//go:embed testdata/seed.css
var seedCSS string

//go:embed testdata/badge-kit.css
var badgeKitCSS string

// SceneLabels maps node IDs to Chinese display labels.
var SceneLabels = map[string]string{
	"stage":          "预览舞台 #stage",
	"hero":           "顶部横幅 .hero",
	"hero-title":     "横幅标题 .hero__title",
	"hero-subtitle":  "横幅副标题 .hero__subtitle",
	"card-grid":      "卡片区 .card-grid",
	"card-pro":       "专业版卡片 #card-pro",
	"card-media":     "卡片媒体区 .card__media",
	"badge-pro":      "BadgeKit 组件徽章",
	"card-body-pro":  "专业版正文 .card__body",
	"eyebrow-pro":    "专业版眉标 .card__eyebrow",
	"card-title":     "专业版标题 .card__title（默认选中）",
	"tagline-pro":    "专业版副标题 .card__tagline",
	"features-pro":   "功能列表 .card__features",
	"feature-pro-1":  "功能项 · 无限项目",
	"feature-pro-2":  "功能项 · 权限审计",
	"meta-pro":       "价格行 .card__meta",
	"price-pro":      "价格 .card__price ¥99",
	"unit-pro":       "计价单位 .card__unit",
	"btn-pro":        "升级按钮 .card__btn.btn-primary",
	"card-draft":     "隐藏草稿卡片 #card-draft",
	"card-free":      "免费版卡片 #card-free",
	"card-body-free": "免费版正文 .card__body",
	"eyebrow-free":   "免费版眉标 .card__eyebrow",
	"title-free":     "免费版标题 .card__title",
	"tagline-free":   "免费版副标题 .card__tagline",
	"features-free":  "免费功能列表",
	"feature-free-1": "功能项 · 3 个项目",
	"meta-free":      "免费价格行",
	"price-free":     "价格 .card__price ¥0",
	"unit-free":      "计价单位 .card__unit",
	"btn-free":       "免费开始按钮 .card__btn",
	"stage-footer":   "页脚 .stage-footer",
}

// BackgroundHeroV2CSS is the deterministic async background change used by the
// dependency-boundary scenario.
const BackgroundHeroV2CSS = `/* @id: bg-hero-v2 @bg:event-bg-hero-v2 */
#stage .hero {
  background: linear-gradient(135deg, #0f766e 0%, #22d3ee 100%);
  box-shadow: 0 12px 32px rgba(14, 116, 144, 0.35);
}
`

// DefaultScene builds the fixed demo document and its resource manifest.
func DefaultScene() *Scene {
	dom := buildDOM()
	scene := &Scene{
		ID:       "card-cascade-lab",
		Title:    "CSS 层叠冲突检查器",
		Subtitle: "选择器优先级 · 层叠层 · 继承来源 —— 本地 Go API 驱动的层叠差异定位台",
		Layers:   []string{"reset", "base", "components", "utilities"},
		DOM:      dom,
		Resources: []Resource{
			{
				ID: "res-font-cascade", Kind: "font", Label: "CascadeSans 字体文件",
				Ref: "CascadeSans", Loaded: false, DefaultLoaded: false,
				Note: "字体未加载时，引用它的 font-family 对决标记为资源待处理，不计入活跃冲突。",
			},
			{
				ID: "res-badge-kit", Kind: "component", Label: "BadgeKit 组件包（badge-kit.css）",
				Ref: "badge-kit.css", Loaded: false, DefaultLoaded: false, SheetID: "sheet-badge-kit",
				Note: "组件样式表未加载时整表不参与分析，避免对未加载组件产生虚报。",
			},
		},
		Sheets: []Stylesheet{
			{ID: "sheet-seed", Label: "页面主样式 seed.css", Source: seedCSS, Editable: true},
			{ID: "sheet-badge-kit", Label: "BadgeKit 组件样式 badge-kit.css", Source: badgeKitCSS, ResourceID: "res-badge-kit"},
		},
		CSS:             seedCSS,
		DefaultSelected: "card-title",
		TrackedProps: []string{
			"color", "background", "background-color", "background-image",
			"font-family", "font-size", "font-weight", "line-height", "letter-spacing",
			"display", "opacity", "box-shadow", "border-radius",
		},
		Background: []BackgroundEvent{
			{
				ID:           "bg-hero-v2",
				Label:        "后台推送 · 主题横幅 v2",
				Description:  "后台样式同步到达：注入一条未分层的 .hero background 规则，进入横幅背景冲突；检查器需要定位依赖边界。",
				CSS:          BackgroundHeroV2CSS,
				TargetNodeID: "hero",
			},
		},
	}
	scene.DOMHTML = RenderDOMHTML(dom)
	return scene
}

func node(id, tag string, attrs map[string]string, text string, children ...*Node) *Node {
	return &Node{ID: id, Tag: tag, Attrs: attrs, Text: text, Children: children}
}

// NodeLabel returns the Chinese label for a node id.
func NodeLabel(id string) string {
	if l, ok := SceneLabels[id]; ok {
		return l
	}
	return id
}

func buildDOM() *Node {
	badge := node("badge-pro", "badge-kit", map[string]string{"class": "badge-kit"}, "热门")
	media := node("card-media", "div", map[string]string{"class": "card__media"}, "", badge)

	proBody := node("card-body-pro", "div", map[string]string{"class": "card__body"}, "",
		node("eyebrow-pro", "p", map[string]string{"class": "card__eyebrow"}, "PRO 专业版"),
		node("card-title", "h2", map[string]string{"class": "card__title text-danger"}, "云栖专业版"),
		node("tagline-pro", "p", map[string]string{"class": "card__tagline"}, "为成长型团队设计的协作工作台"),
		node("features-pro", "ul", map[string]string{"class": "card__features"}, "",
			node("feature-pro-1", "li", map[string]string{"class": "card__feature"}, "无限项目与成员"),
			node("feature-pro-2", "li", map[string]string{"class": "card__feature"}, "权限与审计日志"),
		),
		node("meta-pro", "div", map[string]string{"class": "card__meta"}, "",
			node("price-pro", "span", map[string]string{"class": "card__price"}, "¥99"),
			node("unit-pro", "span", map[string]string{"class": "card__unit"}, "/人/月"),
		),
	)
	cardPro := node("card-pro", "article", map[string]string{"id": "card-pro", "class": "card"}, "",
		media, proBody,
		node("btn-pro", "button", map[string]string{"class": "card__btn btn-primary", "type": "button"}, "立即升级"),
	)

	draft := node("card-draft", "article", map[string]string{
		"id": "card-draft", "class": "card card__draft", "hidden": "",
	}, "未发布草稿：内部实验卡片（隐藏元素，不应产生冲突）")

	freeBody := node("card-body-free", "div", map[string]string{"class": "card__body"}, "",
		node("eyebrow-free", "p", map[string]string{"class": "card__eyebrow"}, "FREE 免费版"),
		node("title-free", "h2", map[string]string{"class": "card__title"}, "云栖免费版"),
		node("tagline-free", "p", map[string]string{"class": "card__tagline"}, "轻量起步，随时升级"),
		node("features-free", "ul", map[string]string{"class": "card__features"}, "",
			node("feature-free-1", "li", map[string]string{"class": "card__feature"}, "3 个项目协作"),
		),
		node("meta-free", "div", map[string]string{"class": "card__meta"}, "",
			node("price-free", "span", map[string]string{"class": "card__price"}, "¥0"),
			node("unit-free", "span", map[string]string{"class": "card__unit"}, "永久免费"),
		),
	)
	cardFree := node("card-free", "article", map[string]string{"id": "card-free", "class": "card"}, "",
		freeBody,
		node("btn-free", "button", map[string]string{"class": "card__btn", "type": "button"}, "免费开始"),
	)

	grid := node("card-grid", "section", map[string]string{"class": "card-grid"}, "", cardPro, draft, cardFree)

	hero := node("hero", "header", map[string]string{"id": "hero", "class": "hero"}, "",
		node("hero-title", "h1", map[string]string{"class": "hero__title"}, "云栖协作平台"),
		node("hero-subtitle", "p", map[string]string{"class": "hero__subtitle"}, "让团队的每一次协作都有清晰的层级"),
	)
	footer := node("stage-footer", "footer", map[string]string{"class": "stage-footer"},
		"本地 CSS 层叠诊断 · 规则修改与资源状态均在本机计算")

	return node("stage", "div", map[string]string{"id": "stage", "class": "checker-stage"}, "", hero, grid, footer)
}

// RenderDOMHTML renders the scene DOM to an HTML fragment for the live preview.
func RenderDOMHTML(root *Node) string {
	var b strings.Builder
	var render func(n *Node, depth int)
	render = func(n *Node, depth int) {
		indent := strings.Repeat("  ", depth)
		b.WriteString(indent)
		b.WriteByte('<')
		b.WriteString(n.Tag)
		b.WriteString(` data-node-id="`)
		b.WriteString(html.EscapeString(n.ID))
		b.WriteString(`" data-testid="preview-node"`)
		for _, key := range []string{"id", "class", "type", "hidden", "role", "aria-label"} {
			v, ok := n.Attrs[key]
			if !ok {
				continue
			}
			if key == "hidden" && v == "" {
				b.WriteString(` hidden`)
				continue
			}
			b.WriteByte(' ')
			b.WriteString(key)
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(v))
			b.WriteByte('"')
		}
		for k, v := range n.Attrs {
			if k == "id" || k == "class" || k == "type" || k == "hidden" || k == "role" || k == "aria-label" {
				continue
			}
			b.WriteByte(' ')
			b.WriteString(k)
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(v))
			b.WriteByte('"')
		}
		if len(n.Children) == 0 && n.Text == "" {
			b.WriteString("></")
			b.WriteString(n.Tag)
			b.WriteString(">\n")
			return
		}
		b.WriteByte('>')
		if n.Text != "" {
			b.WriteString(html.EscapeString(n.Text))
		}
		if len(n.Children) > 0 {
			b.WriteByte('\n')
			for _, c := range n.Children {
				render(c, depth+1)
			}
			b.WriteString(indent)
		}
		b.WriteString("</")
		b.WriteString(n.Tag)
		b.WriteString(">\n")
	}
	render(root, 0)
	return b.String()
}
