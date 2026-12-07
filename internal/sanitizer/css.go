package sanitizer

import (
	"regexp"
	"strings"
)

var (
	urlRE          = regexp.MustCompile(`(?i)url\(\s*[^)]*\)`)
	cssCommentRE   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssImportRE    = regexp.MustCompile(`(?i)@import\s[^;}]*[;}]`)
	cssNamespaceRE = regexp.MustCompile(`(?i)@namespace\s[^;}]*[;}]`)
)

// scrubCSSText cleans the contents of an inline <style> element. At-rules
// that pull in external resources are removed and every declaration carrying
// an unsafe value is dropped; empty rule blocks are removed as well.
func (r *Result) scrubCSSText(css string) string {
	changed := false
	if cssCommentRE.MatchString(css) {
		changed = true
	}
	css = cssCommentRE.ReplaceAllString(css, "")
	for _, re := range []*regexp.Regexp{cssImportRE, cssNamespaceRE} {
		if re.MatchString(css) {
			changed = true
			r.add(Finding{Code: "external_css_removed", Severity: "danger",
				Element: "style", Target: re.String(),
				Detail: "external CSS at-rule dropped"})
		}
		css = re.ReplaceAllString(css, "")
	}

	var b strings.Builder
	var selector strings.Builder
	var block strings.Builder
	inBlock := false

	flushBlock := func() {
		decls := strings.Split(block.String(), ";")
		kept := make([]string, 0, len(decls))
		for _, decl := range decls {
			if strings.TrimSpace(decl) == "" {
				continue
			}
			if unsafeCSSValue(decl) {
				changed = true
				r.add(Finding{Code: "unsafe_css_removed", Severity: "danger",
					Element: "style", Target: strings.TrimSpace(selector.String()),
					Detail: "unsafe CSS declaration dropped: " + strings.TrimSpace(decl)})
				continue
			}
			kept = append(kept, decl)
		}
		if len(kept) > 0 {
			b.WriteString(selector.String())
			b.WriteString("{" + strings.Join(kept, ";") + "}")
		}
		block.Reset()
		selector.Reset()
	}

	for _, ch := range css {
		switch {
		case ch == '{':
			inBlock = true
		case ch == '}':
			if inBlock {
				flushBlock()
				inBlock = false
			}
		case inBlock:
			block.WriteRune(ch)
		default:
			selector.WriteRune(ch)
		}
	}

	if changed {
		return strings.TrimSpace(b.String())
	}
	return css
}
