package cascade

import (
	"regexp"
	"strings"
)

var reURL = regexp.MustCompile(`url\(\s*['"]?([^'")]+)['"]?\s*\)`)
var reQuotedFamily = regexp.MustCompile(`"([^"]+)"|'([^']+)'`)

// inheritableProperties is the set of CSS properties that inherit by default.
var inheritableProperties = map[string]bool{
	"color": true, "font": true, "font-family": true, "font-size": true,
	"font-weight": true, "font-style": true, "line-height": true,
	"letter-spacing": true, "word-spacing": true, "text-align": true,
	"text-indent": true, "text-transform": true, "list-style": true,
	"list-style-type": true, "visibility": true, "direction": true,
	"unicode-bidi": true, "white-space": true,
}

// initialValue gives human-readable initial values for the tracked properties.
func initialValue(prop string) string {
	switch prop {
	case "color":
		return "canvastext（浏览器初始，通常为黑色）"
	case "font-family":
		return "浏览器默认字体（通常为 serif / Times）"
	case "font-size":
		return "medium（通常 16px）"
	case "font-weight":
		return "normal（400）"
	case "line-height":
		return "normal（约 1.2）"
	case "letter-spacing":
		return "normal（0）"
	case "text-align":
		return "start（按书写方向）"
	case "visibility":
		return "visible"
	case "display":
		return "inline（按元素标签的 UA 默认）"
	case "opacity":
		return "1"
	default:
		return "initial（浏览器初始值）"
	}
}

// extractResourceRefs finds font/asset references in a declaration value that
// match modeled resources. Component-sheet gating is handled via Rule.ResourceID.
func extractResourceRefs(prop, value string, resources []Resource) []ResourceRef {
	var refs []ResourceRef
	seen := map[string]bool{}
	add := func(r Resource, target string) {
		key := r.ID + "|" + target
		if seen[key] {
			return
		}
		seen[key] = true
		refs = append(refs, ResourceRef{ResourceID: r.ID, Kind: r.Kind, Target: target})
	}
	if prop == "font-family" || prop == "font" {
		families := []string{}
		for _, m := range reQuotedFamily.FindAllStringSubmatch(value, -1) {
			if m[1] != "" {
				families = append(families, m[1])
			} else if m[2] != "" {
				families = append(families, m[2])
			}
		}
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			part = strings.Trim(part, `"'`)
			if part != "" && !strings.ContainsAny(part, "()") {
				families = append(families, part)
			}
		}
		for _, r := range resources {
			if r.Kind != "font" {
				continue
			}
			for _, fam := range families {
				if strings.EqualFold(strings.TrimSpace(fam), r.Ref) {
					add(r, r.Ref)
				}
			}
		}
	}
	for _, m := range reURL.FindAllStringSubmatch(value, -1) {
		urlTarget := m[1]
		for _, r := range resources {
			if r.Kind == "font" {
				continue
			}
			if strings.Contains(urlTarget, r.Ref) || strings.Contains(r.Ref, urlTarget) {
				add(r, urlTarget)
			}
		}
	}
	return refs
}

// substituteVars resolves var(--name[, fallback]) expressions.
func substituteVars(value string, vars map[string]string, stack []string) string {
	if !strings.Contains(value, "var(") {
		return value
	}
	var b strings.Builder
	i := 0
	for i < len(value) {
		idx := strings.Index(value[i:], "var(")
		if idx < 0 {
			b.WriteString(value[i:])
			break
		}
		b.WriteString(value[i : i+idx])
		open := i + idx + 3 // position of '('
		close := findMatchingParen(value, open)
		if close < 0 {
			b.WriteString(value[i:])
			break
		}
		inner := strings.TrimSpace(value[open+1 : close])
		name, fallback := splitVarArgs(inner)
		name = strings.TrimSpace(name)
		resolved, ok := vars[name]
		if !ok || strings.TrimSpace(resolved) == "" {
			resolved = fallback
		}
		cycle := false
		for _, s := range stack {
			if s == name {
				cycle = true
				break
			}
		}
		if cycle || resolved == "" {
			b.WriteString("")
		} else {
			b.WriteString(substituteVars(resolved, vars, append(stack, name)))
		}
		i = close + 1
	}
	return b.String()
}

func splitVarArgs(inner string) (name, fallback string) {
	depth := 0
	inQuote := byte(0)
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return inner[:i], inner[i+1:]
			}
		}
	}
	return inner, ""
}

func findMatchingParen(s string, open int) int {
	if open >= len(s) || s[open] != '(' {
		return -1
	}
	depth := 0
	inQuote := byte(0)
	for i := open; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// normalizeValue trims and collapses whitespace for change comparison.
func normalizeValue(v string) string {
	v = strings.TrimSpace(v)
	fields := strings.Fields(v)
	return strings.ToLower(strings.Join(fields, " "))
}
