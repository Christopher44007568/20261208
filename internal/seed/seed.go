// Package seed provides the deterministic bilingual sample document served by
// the mock API. The same conceptual paragraphs are embedded in the browser
// engine as an offline fallback; CIDs are the stable identity contract.
package seed

import "bilingualsync/internal/model"

// Document returns the fixed six-concept bilingual release-note document.
func Document() model.DocumentResponse {
	return model.DocumentResponse{
		DocumentID: "doc-release-notes-2026-12",
		Title:      "星轨协作平台 · 12 月发布说明",
		LanguageA:  "zh-CN",
		LanguageB:  "en-US",
		SeedNote:   "固定种子数据；重置接口会恢复同步记录但不改变本种子文档。",
		Blocks: []model.Concept{
			{
				CID:    "C-0001",
				Origin: "seed",
				Rev:    1,
				Zh:     "本月星轨协作平台发布了双语内容同步编辑器，团队可以在同一篇文档中并行维护中文与英文段落。",
				En:     "This month the StarOrbit collaboration platform ships a bilingual content sync editor, letting teams maintain Chinese and English paragraphs side by side.",
			},
			{
				CID:    "C-0002",
				Origin: "seed",
				Rev:    1,
				Zh:     "每个段落都拥有跨语言、跨编辑会话保持不变的概念编号；修改文字只会标记对应语言的复核区间，不会重排整篇文档。",
				En:     "Every paragraph owns a concept identifier that stays stable across languages and editing sessions; editing text only flags the review range in the counterpart language.",
			},
			{
				CID:    "C-0003",
				Origin: "seed",
				Rev:    1,
				Zh:     "当一个段落需要拆成两段时，原概念编号保留在第一段，新段落获得派生编号并记录拆分来源。",
				En:     "When a paragraph is split into two, the original concept ID stays on the first segment while the new segment receives a derived ID with split lineage.",
			},
			{
				CID:    "C-0004",
				Origin: "seed",
				Rev:    1,
				Zh:     "合并相邻段落时，保留靠前段落的概念编号作为合并目标，被合并编号进入谱系记录，任何无关段落都不会被判定为变化。",
				En:     "When adjacent paragraphs are merged, the earlier concept ID survives as the merge target and the retired ID is kept in lineage; unrelated paragraphs are never reported as changed.",
			},
			{
				CID:    "C-0005",
				Origin: "seed",
				Rev:    1,
				Zh:     "复核提示在用户确认译文后清除；若源文随后再次修改，同一区间会重新打开，未确认的译文始终可以继续编辑。",
				En:     "A review prompt is cleared only after the translator confirms the wording; if the source changes again the same range reopens, and unconfirmed translations remain editable.",
			},
			{
				CID:    "C-0006",
				Origin: "seed",
				Rev:    1,
				Zh:     "后端 Mock API 记录每次同步请求的来源、逐项成功与失败记录，第二次执行会自动跳过已经完成的概念。",
				En:     "The Go mock API records the source of every sync request plus per-item success and failure traces; a second run automatically skips concepts already completed.",
			},
		},
	}
}

// CIDs returns the seed concept IDs in display order.
func CIDs() []string {
	blocks := Document().Blocks
	ids := make([]string, len(blocks))
	for i, b := range blocks {
		ids[i] = b.CID
	}
	return ids
}
