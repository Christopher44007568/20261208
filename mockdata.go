package main

// Operation describes one "颜色函环节" entry served by the mock API.
type Operation struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"` // color-mix | relative | static
	Role           string `json:"role"` // text | overlay | focus
	SurfaceIsPanel bool   `json:"surfaceIsPanel"`
	Function       string `json:"function"`
	Fallback       string `json:"fallback"`
	FallbackSource string `json:"fallbackSource"`
	Foreground     string `json:"foreground,omitempty"`
	Surface        string `json:"surface,omitempty"`
}

func defaultOperations() []Operation {
	return []Operation{
		{
			ID: "op-001", Name: "品牌按钮表面", Kind: "color-mix", Role: "text",
			Function:       "color-mix(in oklab, #2563eb 95%, white)",
			Fallback:       "#2f5fc0",
			FallbackSource: "design-tokens v3 / button.surface",
			Foreground:     "#ffffff", Surface: "#2f5fc0",
		},
		{
			ID: "op-002", Name: "次要文本", Kind: "relative", Role: "text",
			SurfaceIsPanel: true,
			Function:       "rgb(from #1f2937 r g b / 0.86)",
			Fallback:       "#3c4654",
			FallbackSource: "design-tokens v3 / text.secondary",
			Foreground:     "#3c4654", Surface: "#eef2f7",
		},
		{
			ID: "op-003", Name: "卡片描边", Kind: "static", Role: "text",
			SurfaceIsPanel: true,
			Function:       "#cbd5e1",
			Fallback:       "#cbd5e1",
			FallbackSource: "design-tokens v3 / border.subtle",
			Foreground:     "#475569", Surface: "#f8fafc",
		},
		{
			ID: "op-004", Name: "遮罩层文字", Kind: "color-mix", Role: "overlay",
			Function:       "color-mix(in srgb, #0f172a 65%, transparent)",
			Fallback:       "rgba(15, 23, 42, 0.65)",
			FallbackSource: "design-tokens v3 / overlay.scrim",
			Foreground:     "#f8fafc", Surface: "rgba(15, 23, 42, 0.65)",
		},
		{
			ID: "op-005", Name: "输入焦点轮廓", Kind: "relative", Role: "focus",
			Function:       "rgb(from #0369a1 r g b)",
			Fallback:       "#0369a1",
			FallbackSource: "design-tokens v3 / focus.ring",
			Foreground:     "#0369a1", Surface: "#eef2f7",
		},
		{
			ID: "op-006", Name: "成功徽标", Kind: "color-mix", Role: "text",
			Function:       "color-mix(in oklab, #16a34a 82%, white)",
			Fallback:       "#55b077",
			FallbackSource: "design-tokens v3 / badge.success",
			Foreground:     "#0b3d1d", Surface: "#55b077",
		},
	}
}

// stressOperations includes a blank fallback and an unparseable function so
// the preview can demonstrate the error / apply-gate behaviour.
func stressOperations() []Operation {
	ops := defaultOperations()
	ops = append(ops,
		Operation{
			ID: "op-901", Name: "缺失回退（空白）", Kind: "color-mix", Role: "text",
			Function:       "color-mix(in oklch, oklch(0.5 0.2 290) 70%, white)",
			Fallback:       "   ",
			FallbackSource: "design-tokens v3 / purple.surface",
			Foreground:     "#ffffff", Surface: "#ffffff",
		},
		Operation{
			ID: "op-902", Name: "非法函数语法", Kind: "relative", Role: "focus",
			Function:       "rgb(from not-a-color r g b)",
			Fallback:       "#b91c1c",
			FallbackSource: "design-tokens v3 / danger.ring",
			Foreground:     "#b91c1c", Surface: "#f8fafc",
		},
	)
	return ops
}

type scenarioDef struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Empty       bool   `json:"empty"`
}

var scenarios = []scenarioDef{
	{"default", "默认场景", "常规颜色函环节操作集合", false},
	{"empty", "空结果样例", "API 返回空结果，页面展示空状态而非空白颜色", true},
	{"stress", "压力场景", "包含空白回退与非法语法，用于验证错误与写入闸门", false},
}
