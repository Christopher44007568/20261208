package secureprint

import (
	"regexp"
	"strings"
)

var (
	scriptTagRE  = regexp.MustCompile(`(?is)<\s*script.*?<\s*/\s*script\s*>`)
	openScriptRE = regexp.MustCompile(`(?is)<\s*/?\s*script[^>]*>`)
	objectTagRE  = regexp.MustCompile(`(?is)<\s*/?\s*(object|embed|iframe|applet|link|meta|base|form)[^>]*>`)
	eventAttrRE  = regexp.MustCompile(`(?is)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	jsURLRE      = regexp.MustCompile(`(?is)(href|src|xlink:href)\s*=\s*("|')\s*javascript:[^"']*("|')`)
	styleExprRE  = regexp.MustCompile(`(?is)expression\s*\(.*\)`)
	dataBindRE   = regexp.MustCompile(`(?is)\s+(ng-[a-z-]+|v-[a-z:-]+|:on[a-z]+)\s*=\s*("[^"]*"|'[^']*')`)
)

// SanitizeHTML removes every executable construct from a field value:
// script/object tags, event-handler attributes, javascript: URLs and
// CSS expressions. Plain markup and text survive untouched.
func SanitizeHTML(value string) string {
	cleaned := scriptTagRE.ReplaceAllString(value, "")
	cleaned = openScriptRE.ReplaceAllString(cleaned, "")
	cleaned = objectTagRE.ReplaceAllString(cleaned, "")
	for {
		next := eventAttrRE.ReplaceAllString(cleaned, "")
		next = dataBindRE.ReplaceAllString(next, "")
		next = jsURLRE.ReplaceAllString(next, `$1=$2$3`)
		next = styleExprRE.ReplaceAllString(next, "")
		if next == cleaned {
			break
		}
		cleaned = next
	}
	return strings.TrimSpace(cleaned)
}

// SanitizePage returns a copy of the page whose field values are sanitized.
func SanitizePage(page PrintPage) PrintPage {
	clean := page
	clean.Fields = make([]PrintField, len(page.Fields))
	for i, field := range page.Fields {
		field.Value = SanitizeHTML(field.Value)
		field.Original = "" // sanitized output never carries the raw value
		clean.Fields[i] = field
	}
	return clean
}
