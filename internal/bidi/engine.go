package bidi

import "errors"

// Bidi isolate controls used by the inserter. They are display-only and are
// stripped from every copy/semantic representation returned by the engine.
const (
	LRI rune = '\u2066'
	RLI rune = '\u2067'
	FSI rune = '\u2068'
	PDI rune = '\u2069'
)

const (
	KindBracket Kind = "bracket"
	KindComma   Kind = "comma"
	KindQuote   Kind = "quote"

	Auto Direction = "auto"
	LTR  Direction = "ltr"
	RTL  Direction = "rtl"
)

type Kind string
type Direction string

type Rule struct {
	Kind      Kind      `json:"kind"`
	Bracket   string    `json:"bracket,omitempty"`
	Comma     string    `json:"comma,omitempty"`
	Quote     string    `json:"quote,omitempty"`
	Direction Direction `json:"direction,omitempty"`
}

type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type Insertion struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

type UndoRecord struct {
	Before   string      `json:"before"`
	After    string      `json:"after"`
	Rule     Rule        `json:"rule"`
	Applied  bool        `json:"applied"`
	Inserted []Insertion `json:"inserted,omitempty"`
	Skipped  []Span      `json:"skipped,omitempty"`
}

type Result struct {
	Text     string     `json:"text"`
	CopyText string     `json:"copyText"`
	Added    bool       `json:"added"`
	Skipped  []Span     `json:"skipped"`
	Undo     UndoRecord `json:"undo"`
}

var (
	ErrSelection = errors.New("selection is outside the text")
	ErrRule      = errors.New("invalid punctuation rule")
	ErrUndoStale = errors.New("text no longer matches the undo record")
	ErrDirection = errors.New("invalid direction")

	bracketPairs = map[string]bool{
		"()": true, "[]": true, "{}": true, "（）": true, "「」": true, "﴿﴾": true,
	}
	commaGlyphs = map[string]bool{",": true, "،": true}
	quotes      = map[string][2]string{
		"straight":  {`"`, `"`},
		"curly":     {"“", "”"},
		"guillemet": {"«", "»"},
		"arabic":    {"»", "«"},
	}
)
