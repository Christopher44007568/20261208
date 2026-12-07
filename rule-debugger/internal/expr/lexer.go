package expr

import (
	"fmt"
	"unicode"
)

type tokenKind int

const (
	tkNumber tokenKind = iota
	tkString
	tkIdent
	tkOp
	tkEOF
)

type token struct {
	kind tokenKind
	val  string
	pos  int
}

// lexer turns a condition expression into a token stream.
type lexer struct {
	src string
	pos int
}

func lex(src string) ([]token, error) {
	l := &lexer{src: src}
	var out []token
	for {
		l.skipSpace()
		if l.pos >= len(l.src) {
			out = append(out, token{kind: tkEOF, pos: l.pos})
			return out, nil
		}
		start := l.pos
		c := l.src[l.pos]
		switch {
		case c == '"' || c == '\'':
			t, err := l.readString()
			if err != nil {
				return nil, err
			}
			out = append(out, t)
		case unicode.IsDigit(rune(c)):
			out = append(out, l.readNumber())
		case isIdentStart(c):
			out = append(out, l.readIdent())
		default:
			t, err := l.readOperator(start)
			if err != nil {
				return nil, err
			}
			out = append(out, t)
		}
	}
}

func (l *lexer) skipSpace() {
	for l.pos < len(l.src) && unicode.IsSpace(rune(l.src[l.pos])) {
		l.pos++
	}
}

func (l *lexer) readString() (token, error) {
	quote := l.src[l.pos]
	start := l.pos
	l.pos++
	var buf []byte
	for l.pos < len(l.src) && l.src[l.pos] != quote {
		buf = append(buf, l.src[l.pos])
		l.pos++
	}
	if l.pos >= len(l.src) {
		return token{}, fmt.Errorf("位置 %d: 字符串缺少结束引号", start)
	}
	l.pos++ // closing quote
	return token{kind: tkString, val: string(buf), pos: start}, nil
}

func (l *lexer) readNumber() token {
	start := l.pos
	for l.pos < len(l.src) && unicode.IsDigit(rune(l.src[l.pos])) {
		l.pos++
	}
	if l.pos+1 < len(l.src) && l.src[l.pos] == '.' && unicode.IsDigit(rune(l.src[l.pos+1])) {
		l.pos++
		for l.pos < len(l.src) && unicode.IsDigit(rune(l.src[l.pos])) {
			l.pos++
		}
	}
	return token{kind: tkNumber, val: l.src[start:l.pos], pos: start}
}

func (l *lexer) readIdent() token {
	start := l.pos
	for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
		l.pos++
	}
	return token{kind: tkIdent, val: l.src[start:l.pos], pos: start}
}

func (l *lexer) readOperator(start int) (token, error) {
	two := ""
	if l.pos+1 < len(l.src) {
		two = l.src[l.pos : l.pos+2]
	}
	switch two {
	case ">=", "<=", "==", "!=", "&&", "||":
		l.pos += 2
		return token{kind: tkOp, val: two, pos: start}, nil
	}
	switch l.src[l.pos] {
	case '+', '-', '*', '/', '(', ')', '>', '<', '!':
		op := l.src[l.pos : l.pos+1]
		l.pos++
		return token{kind: tkOp, val: op, pos: start}, nil
	}
	return token{}, fmt.Errorf("位置 %d: 无法识别的字符 %q", start, l.src[l.pos])
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || unicode.IsDigit(rune(c))
}
