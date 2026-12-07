package engine

// Lex splits a template into text and tag tokens, recording the source line
// and column of every tag for diagnostics.
func Lex(src string) ([]Token, error) {
	var tokens []Token
	line, col := 1, 1
	i := 0
	textStart := 0

	flushText := func(end int) {
		if end > textStart {
			tokens = append(tokens, Token{
				Kind:  TokenText,
				Text:  src[textStart:end],
				Line:  line,
				Col:   col,
				Start: textStart,
				End:   end,
			})
		}
	}

	n := len(src)
	for i < n {
		if src[i] == '{' && i+1 < n && src[i+1] == '{' {
			openLine, openCol := line, col
			openStart := i
			flushText(i)

			j := i + 2
			for j+1 < n && !(src[j] == '}' && src[j+1] == '}') {
				j++
			}
			if j+1 >= n {
				return nil, &Error{
					Line: openLine, Col: openCol,
					Expr:   src[openStart:],
					Reason: "unclosed tag: missing }}",
				}
			}
			inner := trimSpace(src[i+2 : j])
			tok, err := classify(inner, openLine, openCol, openStart, j+2)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, tok)

			// Advance source position accounting for newlines inside the tag.
			for k := i; k < j+2; k++ {
				if src[k] == '\n' {
					line++
					col = 1
				} else {
					col++
				}
			}
			i = j + 2
			textStart = i
			continue
		}
		if src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
		i++
	}
	flushText(n)
	return tokens, nil
}

func classify(inner string, line, col, start, end int) (Token, error) {
	tok := Token{Text: inner, Line: line, Col: col, Start: start, End: end}
	switch {
	case inner == "":
		return tok, &Error{Line: line, Col: col, Expr: inner, Reason: "empty tag"}
	case inner == "else":
		tok.Kind = TokenElse
	case inner == "endif":
		tok.Kind = TokenEndIf
	case hasPrefixWord(inner, "if "):
		tok.Kind = TokenIf
		tok.Text = trimSpace(inner[2:])
	case hasPrefixWord(inner, "elseif "):
		tok.Kind = TokenElseIf
		tok.Text = trimSpace(inner[6:])
	case hasPrefixWord(inner, "each "):
		name, expr, ok := parseEachHead(inner)
		if !ok {
			return tok, &Error{Line: line, Col: col, Expr: inner,
				Reason: "each tag must look like: each item in list"}
		}
		tok.Kind = TokenEach
		tok.VarName = name
		tok.Text = expr
	case hasPrefixWord(inner, "endeach"):
		tok.Kind = TokenEndEach
		tok.Text = trimSpace(inner[len("endeach"):])
	default:
		tok.Kind = TokenVar
	}
	return tok, nil
}

func parseEachHead(inner string) (name, expr string, ok bool) {
	rest := trimSpace(inner[len("each"):])
	inIdx := indexWord(rest, "in")
	if inIdx < 1 {
		return "", "", false
	}
	name = trimSpace(rest[:inIdx])
	expr = trimSpace(rest[inIdx+2:])
	if name == "" || expr == "" || !isIdent(name) {
		return "", "", false
	}
	return name, expr, true
}

func hasPrefixWord(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func indexWord(s, word string) int {
	for i := 0; i+len(word) <= len(s); i++ {
		if s[i:i+len(word)] == word {
			left := i == 0 || isSpace(s[i-1])
			right := i+len(word) == len(s) || isSpace(s[i+len(word)])
			if left && right {
				return i
			}
		}
	}
	return -1
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(i > 0 && c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}
