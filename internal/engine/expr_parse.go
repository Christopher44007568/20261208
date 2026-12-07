package engine

import (
	"strconv"
	"strings"
)

type exprScanner struct {
	src  string
	pos  int
	line int
	col  int
	base lineCol // position of the expression start within the template
	raw  string
}

type lineCol struct{ line, col int }

type exprToken struct {
	kind string
	text string
	line int
	col  int
}

// ParseExpr parses an expression. baseLoc locates the expression inside the
// template source so parse failures report template-level line/column.
func ParseExpr(src string, baseLoc lineCol) (Expr, error) {
	s := &exprScanner{src: src, pos: 0, line: 1, col: 1, base: baseLoc, raw: src}
	toks, err := s.scan()
	if err != nil {
		return nil, err
	}
	p := &exprParser{toks: toks, raw: src}
	expr, err := p.parseBinary(0)
	if err != nil {
		return nil, err
	}
	if p.peek().kind != "eof" {
		t := p.peek()
		return nil, syntaxError(t.line, t.col, src, "unexpected token "+t.text)
	}
	return expr, nil
}

var exprSymbols = map[string]string{
	"==": "op", "!=": "op", ">=": "op", "<=": "op", ">": "op", "<": "op",
	"&&": "op", "||": "op", "+": "op", "-": "op", "*": "op", "/": "op",
	"%": "op", "!": "op", "(": "lparen", ")": "rparen", ".": "dot",
}

func (s *exprScanner) scan() ([]exprToken, error) {
	var toks []exprToken
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			s.advance()
			continue
		}
		line, col := s.absPos()
		two := ""
		if s.pos+1 < len(s.src) {
			two = s.src[s.pos : s.pos+2]
		}
		if kind, ok := exprSymbols[two]; ok && kind == "op" {
			toks = append(toks, exprToken{"op", two, line, col})
			s.advance()
			s.advance()
			continue
		}
		if kind, ok := exprSymbols[string(c)]; ok {
			toks = append(toks, exprToken{kind, string(c), line, col})
			s.advance()
			continue
		}
		if c == '"' || c == '\'' {
			lit, err := s.scanString(c)
			if err != nil {
				return nil, err
			}
			toks = append(toks, exprToken{"string", lit, line, col})
			continue
		}
		if c >= '0' && c <= '9' {
			num := s.scanNumber()
			toks = append(toks, exprToken{"number", num, line, col})
			continue
		}
		if isIdentChar(c) {
			word := s.scanIdent()
			kind := "ident"
			if word == "true" || word == "false" || word == "nil" || word == "null" {
				kind = "keyword"
			}
			toks = append(toks, exprToken{kind, word, line, col})
			continue
		}
		return nil, syntaxError(line, col, s.raw, "unexpected character "+string(c))
	}
	line, col := s.absPos()
	toks = append(toks, exprToken{"eof", "", line, col})
	return toks, nil
}

func (s *exprScanner) advance() {
	if s.pos < len(s.src) {
		if s.src[s.pos] == '\n' {
			s.line++
			s.col = 1
		} else {
			s.col++
		}
		s.pos++
	}
}

func (s *exprScanner) absPos() (int, int) {
	if s.line == 1 {
		return s.base.line, s.base.col + s.col - 1
	}
	return s.base.line + s.line - 1, s.col
}

func (s *exprScanner) scanString(quote byte) (string, error) {
	startLine, startCol := s.absPos()
	s.advance()
	var sb strings.Builder
	for s.pos < len(s.src) && s.src[s.pos] != quote {
		c := s.src[s.pos]
		if c == '\\' && s.pos+1 < len(s.src) {
			esc := s.src[s.pos+1]
			switch esc {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case '\\':
				sb.WriteByte('\\')
			case '"':
				sb.WriteByte('"')
			case '\'':
				sb.WriteByte('\'')
			default:
				line, col := s.absPos()
				return "", syntaxError(line, col, s.raw, "invalid escape \\"+string(esc))
			}
			s.advance()
			s.advance()
			continue
		}
		sb.WriteByte(c)
		s.advance()
	}
	if s.pos >= len(s.src) {
		return "", syntaxError(startLine, startCol, s.raw, "unterminated string literal")
	}
	s.advance() // closing quote
	return sb.String(), nil
}

func (s *exprScanner) scanNumber() string {
	start := s.pos
	for s.pos < len(s.src) && (isDigit(s.src[s.pos]) || s.src[s.pos] == '.') {
		s.advance()
	}
	return s.src[start:s.pos]
}

func (s *exprScanner) scanIdent() string {
	start := s.pos
	for s.pos < len(s.src) && isIdentChar(s.src[s.pos]) {
		s.advance()
	}
	return s.src[start:s.pos]
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isIdentChar(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || isDigit(c)
}

var precedence = map[string]int{
	"||": 1, "&&": 2,
	"==": 3, "!=": 3,
	">": 4, "<": 4, ">=": 4, "<=": 4,
	"+": 5, "-": 5,
	"*": 6, "/": 6, "%": 6,
}

type exprParser struct {
	toks []exprToken
	idx  int
	raw  string
}

func (p *exprParser) peek() exprToken { return p.toks[p.idx] }

func (p *exprParser) next() exprToken {
	t := p.toks[p.idx]
	p.idx++
	return t
}

func (p *exprParser) parseBinary(minPrec int) (Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == "op" {
		op := p.peek().text
		prec, ok := precedence[op]
		if !ok || prec < minPrec {
			break
		}
		opTok := p.next()
		right, err := p.parseBinary(prec + 1)
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Op: op, Left: left, Right: right,
			Line: opTok.line, Col: opTok.col, Raw: p.raw}
	}
	return left, nil
}

func (p *exprParser) parseUnary() (Expr, error) {
	t := p.peek()
	if t.kind == "op" && (t.text == "!" || t.text == "-") {
		p.next()
		inner, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &UnaryExpr{Op: t.text, Inner: inner, Line: t.line, Col: t.col, Raw: p.raw}, nil
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (Expr, error) {
	t := p.next()
	switch t.kind {
	case "number":
		v, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			return nil, syntaxError(t.line, t.col, p.raw, "invalid number "+t.text)
		}
		return &LiteralExpr{Value: v}, nil
	case "string":
		return &LiteralExpr{Value: t.text}, nil
	case "keyword":
		switch t.text {
		case "true":
			return &LiteralExpr{Value: true}, nil
		case "false":
			return &LiteralExpr{Value: false}, nil
		default:
			return &LiteralExpr{Value: nil}, nil
		}
	case "ident":
		keys := []string{t.text}
		for p.peek().kind == "dot" {
			p.next()
			key := p.next()
			if key.kind != "ident" {
				return nil, syntaxError(key.line, key.col, p.raw,
					"expected property name after '.'")
			}
			keys = append(keys, key.text)
		}
		return &PathExpr{Name: keys[0], Keys: keys}, nil
	case "lparen":
		inner, err := p.parseBinary(0)
		if err != nil {
			return nil, err
		}
		if p.peek().kind != "rparen" {
			c := p.peek()
			return nil, syntaxError(c.line, c.col, p.raw, "missing closing parenthesis")
		}
		p.next()
		return inner, nil
	case "eof":
		return nil, syntaxError(t.line, t.col, p.raw, "unexpected end of expression")
	default:
		return nil, syntaxError(t.line, t.col, p.raw, "unexpected token "+t.text)
	}
}
