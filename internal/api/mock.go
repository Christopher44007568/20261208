package api

import (
	"fmt"
	"hash/fnv"

	"bidi-punct/internal/bidi"
)

type Record struct {
	ID          string    `json:"id"`
	BusinessKey string    `json:"businessKey"`
	Title       string    `json:"title"`
	Text        string    `json:"text"`
	Rule        bidi.Rule `json:"rule"`
	Revision    int       `json:"revision"`
	Status      string    `json:"status"`
	UpdatedAt   string    `json:"updatedAt"`
}

type RecordsPayload struct {
	Key         string   `json:"key"`
	Records     []Record `json:"records"`
	Source      string   `json:"source"`
	Retryable   bool     `json:"retryable"`
	GeneratedAt string   `json:"generatedAt"`
}

const mockTimestamp = "2026-12-08T00:00:00Z"

// MockRecords returns stable, business-key-derived mock records. The same key
// always produces the same records so local retries are safe and idempotent.
func MockRecords(key string) RecordsPayload {
	records := fixtureRecords(key)
	if len(records) == 0 {
		records = generatedRecords(key)
	}
	return RecordsPayload{
		Key:         key,
		Records:     records,
		Source:      "local-mock",
		Retryable:   true,
		GeneratedAt: mockTimestamp,
	}
}

func fixtureRecords(key string) []Record {
	switch key {
	case "bidi-punctuation":
		return []Record{
			{
				ID: "bp-001", BusinessKey: key, Title: "拉丁短语嵌入阿拉伯段落",
				Text:     "هذا نص عربي (Latin phrase) ثم عربي.",
				Rule:     bidi.Rule{Kind: bidi.KindBracket, Bracket: "()", Direction: bidi.Auto},
				Revision: 1, Status: "ready", UpdatedAt: mockTimestamp,
			},
			{
				ID: "bp-002", BusinessKey: key, Title: "阿拉伯逗号位于混合边界",
				Text:     "قيمة 42، ثم النص العربي",
				Rule:     bidi.Rule{Kind: bidi.KindComma, Comma: "،", Direction: bidi.RTL},
				Revision: 2, Status: "ready", UpdatedAt: mockTimestamp,
			},
			{
				ID: "bp-003", BusinessKey: key, Title: "双向引号包裹术语",
				Text:     "阿拉伯语 «bidi isolate» 排版示例",
				Rule:     bidi.Rule{Kind: bidi.KindQuote, Quote: "guillemet", Direction: bidi.Auto},
				Revision: 3, Status: "ready", UpdatedAt: mockTimestamp,
			},
		}
	case "mixed-samples":
		return []Record{
			{
				ID: "ms-001", BusinessKey: key, Title: "问候语混合",
				Text:     "مرحبا Hello عالم",
				Rule:     bidi.Rule{Kind: bidi.KindQuote, Quote: "curly", Direction: bidi.RTL},
				Revision: 1, Status: "ready", UpdatedAt: mockTimestamp,
			},
			{
				ID: "ms-002", BusinessKey: key, Title: "URL 与阿拉伯文本",
				Text:     "زيارة https://example.com/ar للتفاصيل",
				Rule:     bidi.Rule{Kind: bidi.KindBracket, Bracket: "[]", Direction: bidi.LTR},
				Revision: 1, Status: "ready", UpdatedAt: mockTimestamp,
			},
		}
	case "rule-presets":
		return []Record{
			{
				ID: "rp-001", BusinessKey: key, Title: "括号：自动隔离",
				Text:     "عربي (Latin) عربي",
				Rule:     bidi.Rule{Kind: bidi.KindBracket, Bracket: "()", Direction: bidi.Auto},
				Revision: 1, Status: "ready", UpdatedAt: mockTimestamp,
			},
			{
				ID: "rp-002", BusinessKey: key, Title: "引号：RTL 强制方向",
				Text:     "«نص مختلط»",
				Rule:     bidi.Rule{Kind: bidi.KindQuote, Quote: "arabic", Direction: bidi.RTL},
				Revision: 1, Status: "ready", UpdatedAt: mockTimestamp,
			},
			{
				ID: "rp-003", BusinessKey: key, Title: "逗号：拉丁字形",
				Text:     "alpha, beta والبقية عربي",
				Rule:     bidi.Rule{Kind: bidi.KindComma, Comma: ",", Direction: bidi.LTR},
				Revision: 1, Status: "ready", UpdatedAt: mockTimestamp,
			},
		}
	}
	return nil
}

func generatedRecords(key string) []Record {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	base := h.Sum32() % 3
	texts := []string{
		fmt.Sprintf("نص تجريبي %s مع Latin sample ومزيج عربي.", key),
		fmt.Sprintf("بيانات الأعمال %s: alpha beta gamma, ثم عربي.", key),
		fmt.Sprintf("عينة محلية %s «mixed text» للاختبار.", key),
	}
	records := make([]Record, 0, 3)
	for i := 0; i < 3; i++ {
		records = append(records, Record{
			ID:          fmt.Sprintf("%s-%03d", safeID(key), i+1),
			BusinessKey: key,
			Title:       fmt.Sprintf("本地模拟记录 %d", i+1),
			Text:        texts[(int(base)+i)%len(texts)],
			Rule:        []bidi.Rule{{Kind: bidi.KindBracket, Bracket: "()", Direction: bidi.Auto}, {Kind: bidi.KindComma, Comma: "،", Direction: bidi.RTL}, {Kind: bidi.KindQuote, Quote: "curly", Direction: bidi.Auto}}[i],
			Revision:    i + 1,
			Status:      "ready",
			UpdatedAt:   mockTimestamp,
		})
	}
	return records
}

func safeID(key string) string {
	out := make([]rune, 0, len(key))
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '-')
		}
	}
	if len(out) == 0 {
		return "record"
	}
	return string(out)
}
