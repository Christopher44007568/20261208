package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	tagRe    = regexp.MustCompile(`(?s)<([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^<>]*?)?)\s*(/?)>`)
	attrRe   = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*("([^"]*)"|'([^']*)'|[^\s>]+)`)
	iframeRe = regexp.MustCompile(`(?is)<iframe\b[^>]*>(.*?)</iframe>`)
)

// scanHTML 扫描 HTML，返回带上下文的风险列表。只做文本分析，不执行内容。
func scanHTML(html string) []Risk {
	var risks []Risk
	matches := tagRe.FindAllStringSubmatchIndex(html, -1)
	for _, m := range matches {
		tag := strings.ToLower(html[m[2]:m[4]])
		attrsText := ""
		attrsOffset := 0
		if m[4] >= 0 && m[6] >= 0 {
			attrsText = html[m[4]:m[6]]
			attrsOffset = m[4]
		}
		tagStart, tagEnd := m[0], m[1]
		line := 1 + strings.Count(html[:tagStart], "\n")
		context := snippet(html, tagStart, tagEnd)

		attrs := attrRe.FindAllStringSubmatchIndex(attrsText, -1)
		attrIndex := map[string]bool{}
		for _, a := range attrs {
			name := strings.ToLower(attrsText[a[2]:a[3]])
			value := ""
			switch {
			case a[6] >= 0:
				value = attrsText[a[6]:a[7]]
			case a[8] >= 0:
				value = attrsText[a[8]:a[9]]
			default:
				value = attrsText[a[4]:a[5]]
			}
			attrIndex[name] = true
			absStart := attrsOffset + a[0]
			absEnd := attrsOffset + a[1]

			if strings.HasPrefix(name, "on") && len(name) > 2 {
				risks = append(risks, Risk{
					Type: "event-attribute", Tag: tag, Attribute: name,
					Value: value, Context: context, Line: line,
					Start: tagStart, End: tagEnd, AttrStart: absStart, AttrEnd: absEnd,
				})
				continue
			}
			if (name == "href" || name == "src" || name == "xlink:href" || name == "formaction") &&
				isUnsafeURL(value) {
				risks = append(risks, Risk{
					Type: "unsafe-url", Tag: tag, Attribute: name,
					Value: value, Context: context, Line: line,
					Start: tagStart, End: tagEnd, AttrStart: absStart, AttrEnd: absEnd,
				})
				continue
			}
			if name == "style" && isDynamicStyle(value) {
				risks = append(risks, Risk{
					Type: "dynamic-style", Tag: tag, Attribute: name,
					Value: value, Context: context, Line: line,
					Start: tagStart, End: tagEnd, AttrStart: absStart, AttrEnd: absEnd,
				})
			}
		}

		if tag == "iframe" && isHiddenIframe(attrsText, attrIndex) {
			risks = append(risks, Risk{
				Type: "hidden-iframe", Tag: tag, Attribute: "",
				Value: "", Context: context, Line: line,
				Start: tagStart, End: tagEnd, AttrStart: tagStart, AttrEnd: tagEnd,
			})
		}
	}
	for i := range risks {
		risks[i].ID = fmt.Sprintf("r%d", i)
	}
	return risks
}

func isUnsafeURL(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return strings.HasPrefix(v, "javascript:") || strings.HasPrefix(v, "data:") ||
		strings.HasPrefix(v, "vbscript:")
}

func isDynamicStyle(v string) bool {
	v = strings.ToLower(v)
	return strings.Contains(v, "expression(") || strings.Contains(v, "javascript:") ||
		strings.Contains(v, "-moz-binding") || strings.Contains(v, "behavior:")
}

func isHiddenIframe(attrsText string, attrIndex map[string]bool) bool {
	lower := strings.ToLower(attrsText)
	if attrIndex["hidden"] {
		return true
	}
	if strings.Contains(lower, "display:none") || strings.Contains(lower, "display: none") ||
		strings.Contains(lower, "visibility:hidden") || strings.Contains(lower, "visibility: hidden") {
		return true
	}
	zeroSize := regexp.MustCompile(`(width|height)\s*=\s*["']?0["']?`)
	return zeroSize.MatchString(lower)
}

// snippet 截取命中标签的原始上下文（前后各扩 40 字节，限长 240）。
func snippet(html string, start, end int) string {
	lo := start - 40
	if lo < 0 {
		lo = 0
	}
	hi := end + 40
	if hi > len(html) {
		hi = len(html)
	}
	s := html[lo:hi]
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}
