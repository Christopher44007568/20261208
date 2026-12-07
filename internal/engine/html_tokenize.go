package engine

import "strings"

type htmlTokenKind int

const (
	htmlText htmlTokenKind = iota
	htmlStartTag
	htmlEndTag
	htmlSelfCloseTag
	htmlComment
)

type htmlAttr struct {
	key      string
	value    string
	hasValue bool
}

type htmlToken struct {
	kind  htmlTokenKind
	text  string
	name  string
	attrs []htmlAttr
}

func tokenizeHTML(input string) []htmlToken {
	var out []htmlToken
	i := 0
	n := len(input)
	var textBuf strings.Builder

	flushText := func() {
		if textBuf.Len() > 0 {
			out = append(out, htmlToken{kind: htmlText, text: textBuf.String()})
			textBuf.Reset()
		}
	}

	for i < n {
		if input[i] != '<' {
			textBuf.WriteByte(input[i])
			i++
			continue
		}

		rest := input[i:]
		// Comment / doctype / other declarations.
		if strings.HasPrefix(rest, "<!--") {
			flushText()
			end := strings.Index(rest[4:], "-->")
			if end < 0 {
				i = n
			} else {
				i += 4 + end + 3
			}
			out = append(out, htmlToken{kind: htmlComment})
			continue
		}
		if strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?") {
			flushText()
			end := strings.IndexByte(rest, '>')
			if end < 0 {
				i = n
			} else {
				i += end + 1
			}
			out = append(out, htmlToken{kind: htmlComment})
			continue
		}

		end := strings.IndexByte(rest, '>')
		if end < 0 {
			textBuf.WriteString(rest)
			break
		}
		raw := rest[1:end]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed[0] == '>' {
			textBuf.WriteByte('<')
			i++
			continue
		}

		if trimmed[0] == '/' {
			flushText()
			name := strings.TrimSpace(trimmed[1:])
			if sp := strings.IndexAny(name, " \t"); sp >= 0 {
				name = name[:sp]
			}
			out = append(out, htmlToken{kind: htmlEndTag, name: name})
			i += end + 1
			continue
		}

		flushText()
		name, attrs, selfClose := parseTag(trimmed)
		kind := htmlStartTag
		if selfClose {
			kind = htmlSelfCloseTag
		}
		out = append(out, htmlToken{kind: kind, name: name, attrs: attrs})
		i += end + 1
	}
	flushText()
	return out
}

func parseTag(trimmed string) (string, []htmlAttr, bool) {
	selfClose := strings.HasSuffix(trimmed, "/")
	if selfClose {
		trimmed = strings.TrimSpace(trimmed[:len(trimmed)-1])
	}
	parts := splitAttrs(trimmed)
	if len(parts) == 0 {
		return "", nil, selfClose
	}
	name := strings.ToLower(parts[0])
	var attrs []htmlAttr
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq < 0 {
			attrs = append(attrs, htmlAttr{key: strings.ToLower(part), hasValue: false})
			continue
		}
		key := strings.ToLower(part[:eq])
		val := unquoteAttr(part[eq+1:])
		attrs = append(attrs, htmlAttr{key: key, value: val, hasValue: true})
	}
	return name, attrs, selfClose
}

// splitAttrs splits a tag body on whitespace while respecting quoted values.
func splitAttrs(s string) []string {
	var parts []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			cur.WriteByte(c)
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			flush()
			continue
		}
		cur.WriteByte(c)
	}
	flush()
	return parts
}

func unquoteAttr(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}
