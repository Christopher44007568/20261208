// Package engine turns raw phone input into canonical international text
// while preserving the caret position and reporting exactly what changed.
package engine

import (
	"strings"
	"unicode"

	"phoneinput/internal/rules"
)

// Result is the deterministic outcome of formatting one edit.
type Result struct {
	Region         string `json:"region"`
	Known          bool   `json:"known"`
	Formatted      string `json:"formatted"`
	National       string `json:"national"`
	Caret          *int   `json:"caret"`
	DroppedChars   int    `json:"droppedChars"`
	InsertedChars  int    `json:"insertedChars"`
	Truncated      bool   `json:"truncated"`
	PrefixStripped string `json:"prefixStripped,omitempty"`
	Source         string `json:"source"`
	Unprocessed    []int  `json:"unprocessed"`
}

// Request is the API-facing edit description. Caret is a pointer so that
// an absent caret (nil) stays distinct from a caret positioned at zero:
// clearing a field must never be confused with the numeric value zero.
type Request struct {
	Region  string `json:"region"`
	RawText string `json:"rawText"`
	Caret   *int   `json:"caret"`
	Source  string `json:"source"`
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// digits returns every ASCII digit in s, ignoring separators, letters and
// the leading "+" of international notation.
func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// extractNational converts arbitrary raw input into national-significant
// digits for the rule. It recognises a dialled country code or domestic
// trunk prefix, strips exactly one of them and enforces the length cap.
// The returned prefixLen is the number of leading raw digits consumed as
// a prefix (used for caret mapping); unprocessed lists raw-text indices
// that were not consumed (separators and overflow digits).
func extractNational(raw string, rule rules.Rule) (national string, prefixLen int, unprocessed []int, truncated bool, prefix string) {
	all := digits(raw)
	start := 0
	if rule.Known && rule.CountryCode != "" && strings.HasPrefix(all, rule.CountryCode) {
		start = len(rule.CountryCode)
		prefix = "+" + rule.CountryCode
	} else if rule.TrunkPrefix != "" && strings.HasPrefix(all, rule.TrunkPrefix) {
		start = len(rule.TrunkPrefix)
		prefix = rule.TrunkPrefix
	}
	body := all[start:]
	if len(body) > rule.MaxDigits {
		body = body[:rule.MaxDigits]
		truncated = true
	}

	// Map every raw-text index: digit positions consumed in order, the
	// rest are unprocessed.
	consumedDigits := start + len(body)
	digitOrdinal := 0
	for i, r := range raw {
		if !isDigit(r) {
			unprocessed = append(unprocessed, i)
			continue
		}
		if digitOrdinal >= consumedDigits {
			unprocessed = append(unprocessed, i)
		}
		digitOrdinal++
	}
	return body, start, unprocessed, truncated, prefix
}

func render(rule rules.Rule, national string) string {
	if !rule.Known || len(rule.Groups) == 0 {
		// Conservative fallback: invent neither prefix nor separators.
		return national
	}
	var b strings.Builder
	b.WriteByte('+')
	b.WriteString(rule.CountryCode)
	pos, group := 0, 0
	for pos < len(national) {
		b.WriteByte(' ')
		end := pos + rule.Groups[group]
		if end > len(national) {
			end = len(national)
		}
		b.WriteString(national[pos:end])
		pos = end
		group++
		if group >= len(rule.Groups) && pos < len(national) {
			// More digits than the curated groups: keep them raw.
			b.WriteByte(' ')
			b.WriteString(national[pos:])
			break
		}
	}
	return b.String()
}

// separatorsBefore counts grouping spaces in the rendered national segment
// that precede the national-caret position nc.
func separatorsBefore(nationalSegment string, nc int) int {
	seps, digits := 0, 0
	for _, r := range nationalSegment {
		if digits >= nc {
			return seps
		}
		if isDigit(r) {
			digits++
		} else {
			seps++
		}
	}
	return seps
}

// mapCaret converts a caret in the old raw text into a caret in the
// rendered text by counting the digits that precede it.
func mapCaret(raw string, rawCaret, prefixLen, nationalLen int, rule rules.Rule, rendered string) int {
	if rawCaret < 0 {
		rawCaret = 0
	}
	if rawCaret > len(raw) {
		rawCaret = len(raw)
	}
	digitsBefore := 0
	for i := 0; i < rawCaret; i++ {
		if isDigit(rune(raw[i])) {
			digitsBefore++
		}
	}
	nc := digitsBefore - prefixLen
	if nc < 0 {
		nc = 0
	}
	if nc > nationalLen {
		nc = nationalLen
	}
	if !rule.Known || len(rule.Groups) == 0 {
		return nc
	}
	if nationalLen == 0 {
		return len(rule.CountryCode) + 1 // end of "+CC"
	}
	prefixWidth := len(rule.CountryCode) + 1 // "+CC"; segment includes its leading space
	segment := rendered[prefixWidth:]
	return prefixWidth + nc + separatorsBefore(segment, nc)
}

// lcsLength computes the longest common subsequence of two short strings
// (phone inputs are tiny) for character-level inserted/removed counts.
func lcsLength(a, b string) int {
	m, n := len(a), len(b)
	prev := make([]int, n+1)
	cur := make([]int, n+1)
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				cur[j] = prev[j-1] + 1
			} else if prev[j] >= cur[j-1] {
				cur[j] = prev[j]
			} else {
				cur[j] = cur[j-1]
			}
		}
		prev, cur = cur, prev
	}
	return prev[n]
}

// Format applies the region rule to one edit and returns the full result.
func Format(req Request) Result {
	rule, known := rules.Lookup(req.Region)
	national, prefixLen, unprocessed, truncated, prefix := extractNational(req.RawText, rule)
	rendered := render(rule, national)

	res := Result{
		Region:         rule.Region,
		Known:          known,
		Formatted:      rendered,
		National:       national,
		Truncated:      truncated,
		PrefixStripped: prefix,
		Source:         req.Source,
		Unprocessed:    unprocessed,
	}
	if req.Caret != nil {
		mapped := mapCaret(req.RawText, *req.Caret, prefixLen, len(national), rule, rendered)
		res.Caret = &mapped
	}
	common := lcsLength(req.RawText, rendered)
	res.DroppedChars = len(req.RawText) - common
	res.InsertedChars = len(rendered) - common
	return res
}

// SanitizeSource normalises the free-form edit-source label so the API
// always records an explicit provenance for differences.
func SanitizeSource(source string) string {
	switch source {
	case "type", "paste", "backspace", "delete", "region", "init":
		return source
	default:
		if strings.TrimFunc(source, unicode.IsSpace) == "" {
			return "unknown"
		}
		return source
	}
}
