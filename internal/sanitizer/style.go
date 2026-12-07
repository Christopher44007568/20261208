package sanitizer

import "strings"

// StyleReport records how an inline style attribute was filtered.
type StyleReport struct {
	Kept    int
	Removed int
}

// allowedCSSProperties is the safe subset that may survive paste filtering.
// Anything Office-specific (mso-*), behavioral or positioning related is dropped.
var allowedCSSProperties = map[string]bool{
	"color":            true,
	"background":       true,
	"background-color": true,
	"font":             true,
	"font-family":      true,
	"font-size":        true,
	"font-weight":      true,
	"font-style":       true,
	"text-decoration":  true,
	"text-align":       true,
	"vertical-align":   true,
	"line-height":      true,
	"letter-spacing":   true,
	"white-space":      true,
	"border":           true,
	"border-collapse":  true,
	"border-color":     true,
	"border-spacing":   true,
	"border-style":     true,
	"border-width":     true,
	"border-top":       true,
	"border-right":     true,
	"border-bottom":    true,
	"border-left":      true,
	"padding":          true,
	"padding-top":      true,
	"padding-right":    true,
	"padding-bottom":   true,
	"padding-left":     true,
	"margin":           true,
	"margin-top":       true,
	"margin-right":     true,
	"margin-bottom":    true,
	"margin-left":      true,
	"width":            true,
	"height":           true,
	"min-width":        true,
	"max-width":        true,
	"min-height":       true,
	"max-height":       true,
	"table-layout":     true,
	"caption-side":     true,
	"empty-cells":      true,
	"list-style-type":  true,
	"float":            true,
	"clear":            true,
	"display":          true,
	"visibility":       true,
	"text-indent":      true,
	"text-transform":   true,
	"word-break":       true,
	"word-wrap":        true,
	"overflow-wrap":    true,
}

var forbiddenValueMarkers = []string{
	"expression(",
	"javascript:",
	"vbscript:",
	"jscript:",
	"url(",
	"@import",
	"behavior:",
	"-moz-binding",
	"<",
	"\\",
}

// FilterStyle parses an inline style attribute and returns a sanitized
// declaration string plus the number of declarations that were removed.
func FilterStyle(raw string) (string, StyleReport) {
	var report StyleReport
	var kept []string

	for _, decl := range splitDeclarations(raw) {
		colon := strings.IndexByte(decl, ':')
		if colon <= 0 {
			if strings.TrimSpace(decl) != "" {
				report.Removed++
			}
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(decl[:colon]))
		value := strings.TrimSpace(decl[colon+1:])
		if !safeDeclaration(prop, value) {
			report.Removed++
			continue
		}
		kept = append(kept, prop+": "+value)
		report.Kept++
	}
	return strings.Join(kept, "; "), report
}

func safeDeclaration(prop, value string) bool {
	if prop == "" || value == "" {
		return false
	}
	if strings.HasPrefix(prop, "mso-") || strings.HasPrefix(prop, "--") {
		return false
	}
	if !allowedCSSProperties[prop] {
		return false
	}
	lowerValue := strings.ToLower(value)
	for _, marker := range forbiddenValueMarkers {
		if strings.Contains(lowerValue, marker) {
			return false
		}
	}
	return true
}

// splitDeclarations splits on semicolons while honoring parentheses and quotes,
// so values such as font-family lists stay intact.
func splitDeclarations(raw string) []string {
	var decls []string
	var buf strings.Builder
	depth := 0
	var quote byte
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		switch {
		case quote != 0:
			buf.WriteByte(ch)
			if ch == quote && raw[i-1] != '\\' {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
			buf.WriteByte(ch)
		case ch == '(':
			depth++
			buf.WriteByte(ch)
		case ch == ')':
			if depth > 0 {
				depth--
			}
			buf.WriteByte(ch)
		case ch == ';' && depth == 0:
			decls = append(decls, buf.String())
			buf.Reset()
		default:
			buf.WriteByte(ch)
		}
	}
	if buf.Len() > 0 {
		decls = append(decls, buf.String())
	}
	return decls
}
