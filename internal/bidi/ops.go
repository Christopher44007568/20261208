package bidi

import (
	"fmt"
	"strings"
)

// Apply inserts one punctuation rule at the rune selection [start, end).
// The returned UndoRecord is a full snapshot, so restoring it is byte-exact
// even when the rule skipped already-isolated content.
func Apply(text string, start, end int, rule Rule) (Result, error) {
	runes := []rune(text)
	n := len(runes)
	if start < 0 || end < start || end > n {
		return Result{}, ErrSelection
	}
	norm, err := normalizeRule(rule)
	if err != nil {
		return Result{}, err
	}

	iso := isolateFor(norm.Direction)
	var (
		nextRunes []rune
		inserted  []Insertion
		skipped   []Span
		added     bool
	)

	switch norm.Kind {
	case KindBracket, KindQuote:
		open, close, err := punctuationPair(norm)
		if err != nil {
			return Result{}, err
		}
		if wrapped(runes, start, end, iso, open, close) {
			skipped = []Span{{Start: start, End: end}}
			nextRunes = runes
		} else {
			prefix := []rune{iso, open}
			suffix := []rune{close, PDI}
			nextRunes = make([]rune, 0, n+len(prefix)+len(suffix))
			nextRunes = append(nextRunes, runes[:start]...)
			nextRunes = append(nextRunes, prefix...)
			nextRunes = append(nextRunes, runes[start:end]...)
			nextRunes = append(nextRunes, suffix...)
			nextRunes = append(nextRunes, runes[end:]...)
			inserted = []Insertion{
				{Start: start, End: start, Text: string(prefix)},
				{Start: end + len(prefix), End: end + len(prefix), Text: string(suffix)},
			}
			added = true
			skipped = isolatedInside(runes, start, end)
		}
	case KindComma:
		seq := []rune{iso}
		glyph := []rune(norm.Comma)
		seq = append(seq, glyph...)
		seq = append(seq, PDI)
		if equalsAt(runes, end-len(seq), seq) || equalsAt(runes, end, seq) {
			skipped = []Span{{Start: start, End: end}}
			nextRunes = runes
		} else {
			nextRunes = make([]rune, 0, n+len(seq))
			nextRunes = append(nextRunes, runes[:end]...)
			nextRunes = append(nextRunes, seq...)
			nextRunes = append(nextRunes, runes[end:]...)
			inserted = []Insertion{{Start: end, End: end, Text: string(seq)}}
			added = true
			skipped = isolatedInside(runes, start, end)
		}
	default:
		return Result{}, fmt.Errorf("%w: unknown kind %q", ErrRule, rule.Kind)
	}

	after := string(nextRunes)
	undo := UndoRecord{
		Before:   text,
		After:    after,
		Rule:     norm,
		Applied:  added,
		Inserted: inserted,
		Skipped:  skipped,
	}
	return Result{
		Text:     after,
		CopyText: StripControls(after),
		Added:    added,
		Skipped:  skipped,
		Undo:     undo,
	}, nil
}

// Revert restores the full pre-application snapshot. The current text must
// match the recorded "after" state so a stale undo cannot corrupt a newer edit.
func Revert(current string, undo UndoRecord) (string, error) {
	if current != undo.After {
		return "", ErrUndoStale
	}
	return undo.Before, nil
}

func normalizeRule(rule Rule) (Rule, error) {
	if rule.Direction == "" {
		rule.Direction = Auto
	}
	switch rule.Direction {
	case Auto, LTR, RTL:
	default:
		return Rule{}, ErrDirection
	}

	switch rule.Kind {
	case KindBracket:
		if rule.Bracket == "" {
			rule.Bracket = "()"
		}
		if !bracketPairs[rule.Bracket] {
			return Rule{}, fmt.Errorf("%w: bracket %q", ErrRule, rule.Bracket)
		}
	case KindComma:
		if rule.Comma == "" {
			rule.Comma = ","
		}
		if !commaGlyphs[rule.Comma] {
			return Rule{}, fmt.Errorf("%w: comma %q", ErrRule, rule.Comma)
		}
	case KindQuote:
		if rule.Quote == "" {
			rule.Quote = "curly"
		}
		if _, ok := quotes[rule.Quote]; !ok {
			return Rule{}, fmt.Errorf("%w: quote %q", ErrRule, rule.Quote)
		}
	default:
		return Rule{}, fmt.Errorf("%w: kind %q", ErrRule, rule.Kind)
	}
	return rule, nil
}

func punctuationPair(rule Rule) (rune, rune, error) {
	var pair string
	switch rule.Kind {
	case KindBracket:
		pair = rule.Bracket
	case KindQuote:
		p := quotes[rule.Quote]
		return []rune(p[0])[0], []rune(p[1])[0], nil
	}
	runes := []rune(pair)
	if len(runes) != 2 {
		return 0, 0, fmt.Errorf("%w: pair %q must contain two runes", ErrRule, pair)
	}
	return runes[0], runes[1], nil
}

func isolateFor(dir Direction) rune {
	switch dir {
	case LTR:
		return LRI
	case RTL:
		return RLI
	default:
		return FSI
	}
}

func wrapped(runes []rune, start, end int, iso, open, close rune) bool {
	prefix := []rune{iso, open}
	suffix := []rune{close, PDI}
	if equalsAt(runes, start-len(prefix), prefix) && equalsAt(runes, end, suffix) {
		return true
	}
	if equalsAt(runes, start, prefix) && equalsAt(runes, end-len(suffix), suffix) {
		return true
	}
	// Also treat a selection wholly inside an existing wrapper of the same
	// rule as a duplicate. This keeps repeated calls idempotent even when the
	// caller reuses stale offsets instead of offsets shifted by the insert.
	for i := 0; i+len(prefix) <= len(runes); i++ {
		if !equalsAt(runes, i, prefix) {
			continue
		}
		depth := 0
		for j := i; j < len(runes); j++ {
			switch runes[j] {
			case LRI, RLI, FSI:
				depth++
			case PDI:
				depth--
				if depth == 0 {
					if start >= i && end <= j+1 && equalsAt(runes, j-len(suffix)+1, suffix) {
						return true
					}
					i = j
					break
				}
			}
		}
	}
	return false
}

func equalsAt(haystack []rune, at int, needle []rune) bool {
	if at < 0 || at+len(needle) > len(haystack) {
		return false
	}
	for i, r := range needle {
		if haystack[at+i] != r {
			return false
		}
	}
	return true
}

// isolatedInside reports balanced directional isolates already present in the
// selection. They are opaque to the new rule: no second isolate layer is put
// around them and their full state remains in the undo snapshot.
func isolatedInside(runes []rune, start, end int) []Span {
	var spans []Span
	for i := start; i < end; i++ {
		if runes[i] != LRI && runes[i] != RLI && runes[i] != FSI {
			continue
		}
		depth := 0
		for j := i; j < end; j++ {
			switch runes[j] {
			case LRI, RLI, FSI:
				depth++
			case PDI:
				depth--
				if depth == 0 {
					spans = append(spans, Span{Start: i + 1, End: j})
					i = j
				}
			}
		}
	}
	return spans
}

// StripControls removes every bidi formatting/control character, producing the
// semantic (logical-order) text used for copying. It deliberately leaves
// ZWJ/ZWNJ and other orthographic joiners untouched.
func StripControls(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if isBidiControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isBidiControl(r rune) bool {
	switch {
	case r == '\u061c',
		r >= '\u200e' && r <= '\u200f',
		r >= '\u202a' && r <= '\u202e',
		r >= '\u2066' && r <= '\u206f':
		return true
	}
	return false
}

// CountControls is used by the UI to show that generated controls do not
// accumulate on repeated applications.
func CountControls(text string) int {
	count := 0
	for _, r := range text {
		if isBidiControl(r) {
			count++
		}
	}
	return count
}
