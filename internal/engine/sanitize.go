package engine

import (
	"strings"
)

// dangerousElements are removed together with their content.
var dangerousElements = map[string]bool{
	"script": true, "iframe": true, "object": true, "embed": true,
	"link": true, "meta": true, "base": true, "frame": true,
	"frameset": true, "applet": true,
}

// urlAttributes are validated against javascript:/data: injection.
var urlAttributes = map[string]bool{
	"href": true, "src": true, "action": true, "formaction": true,
	"poster": true, "background": true, "cite": true, "data": true,
}

// Sanitize strips every executable construct from rendered HTML. It performs
// a tolerant streaming parse so malformed input can never smuggle a script.
func Sanitize(input string) string {
	tokens := tokenizeHTML(input)
	var sb strings.Builder
	var skipStack []string

	for _, tok := range tokens {
		switch tok.kind {
		case htmlText:
			if len(skipStack) == 0 {
				sb.WriteString(tok.text)
			}
		case htmlComment:
			// Comments (including conditional comments) are dropped.
			continue
		case htmlStartTag, htmlSelfCloseTag:
			name := strings.ToLower(tok.name)
			if dangerousElements[name] {
				if tok.kind == htmlStartTag {
					skipStack = append(skipStack, name)
				}
				continue
			}
			if len(skipStack) > 0 {
				continue
			}
			sb.WriteString(renderOpenTag(name, tok.attrs, tok.kind == htmlSelfCloseTag))
		case htmlEndTag:
			name := strings.ToLower(tok.name)
			if len(skipStack) > 0 && skipStack[len(skipStack)-1] == name {
				skipStack = skipStack[:len(skipStack)-1]
				continue
			}
			if len(skipStack) == 0 && !dangerousElements[name] {
				sb.WriteString("</")
				sb.WriteString(name)
				sb.WriteString(">")
			}
		}
	}
	return sb.String()
}

func renderOpenTag(name string, attrs []htmlAttr, selfClose bool) string {
	var sb strings.Builder
	sb.WriteByte('<')
	sb.WriteString(name)
	for _, attr := range attrs {
		key := strings.ToLower(attr.key)
		if isBannedAttribute(key, attr.value) {
			continue
		}
		sb.WriteByte(' ')
		sb.WriteString(key)
		if attr.hasValue {
			sb.WriteString(`="`)
			sb.WriteString(escapeAttr(attr.value))
			sb.WriteByte('"')
		}
	}
	if selfClose {
		sb.WriteString(" />")
	} else {
		sb.WriteByte('>')
	}
	return sb.String()
}

func isBannedAttribute(key, value string) bool {
	if strings.HasPrefix(key, "on") {
		return true
	}
	switch key {
	case "srcdoc", "style":
		return true
	}
	if urlAttributes[key] {
		cleaned := strings.TrimSpace(strings.ToLower(value))
		cleaned = strings.ReplaceAll(cleaned, "\x00", "")
		if strings.HasPrefix(cleaned, "javascript:") ||
			strings.HasPrefix(cleaned, "vbscript:") ||
			strings.HasPrefix(cleaned, "data:") {
			return true
		}
	}
	return false
}

func escapeAttr(value string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		`"`, "&quot;",
		"<", "&lt;",
		">", "&gt;",
	)
	return replacer.Replace(value)
}
