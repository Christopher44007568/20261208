package fsm

import (
	"fmt"
	"strconv"
	"strings"
)

type tokenKind int

const (
	tkEOF tokenKind = iota
	tkNumber
	tkString
	tkIdent
	tkOp
)

type token struct {
	kind tokenKind
	val  string
	pos  int
}

func tokenize(src string) ([]token, error) {
	tokens := make([]token, 0, len(src)/2+1)
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(' || c == ')' || c == '!' || c == '+' || c == '-' ||
			c == '*' || c == '/' || c == '<' || c == '>' || c == '=':
			if i+1 < len(src) {
				two := src[i : i+2]
				if two == "==" || two == "!=" || two == "<=" || two == ">=" ||
					two == "&&" || two == "||" {
					tokens = append(tokens, token{tkOp, two, i})
					i += 2
					continue
				}
			}
			if c == '=' {
				return nil, fmt.Errorf("unexpected '=' at %d", i)
			}
			tokens = append(tokens, token{tkOp, string(c), i})
			i++
		case c == '&' || c == '|':
			if i+1 < len(src) && src[i+1] == c {
				tokens = append(tokens, token{tkOp, string(c) + string(c), i})
				i += 2
				continue
			}
			return nil, fmt.Errorf("unexpected %q at %d", c, i)
		case c >= '0' && c <= '9' || c == '.':
			start := i
			for i < len(src) && (src[i] >= '0' && src[i] <= '9' || src[i] == '.') {
				i++
			}
			tokens = append(tokens, token{tkNumber, src[start:i], start})
		case c == '"' || c == '\'':
			quote := c
			start := i
			i++
			var sb strings.Builder
			for i < len(src) && src[i] != quote {
				if src[i] == '\\' && i+1 < len(src) {
					i++
				}
				sb.WriteByte(src[i])
				i++
			}
			if i >= len(src) {
				return nil, fmt.Errorf("unterminated string at %d", start)
			}
			i++
			tokens = append(tokens, token{tkString, sb.String(), start})
		case isIdentStart(c):
			start := i
			for i < len(src) && isIdentPart(src[i]) {
				i++
			}
			tokens = append(tokens, token{tkIdent, src[start:i], start})
		default:
			return nil, fmt.Errorf("unexpected character %q at %d", c, i)
		}
	}
	tokens = append(tokens, token{tkEOF, "", len(src)})
	return tokens, nil
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9'
}

type parser struct {
	tokens []token
	pos    int
}

// EvalExpression evaluates a guard/assignment expression against variables.
func EvalExpression(src string, vars map[string]interface{}) (interface{}, error) {
	tokens, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	node, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tkEOF {
		return nil, fmt.Errorf("unexpected token %q at %d", p.peek().val, p.peek().pos)
	}
	return node.eval(vars)
}

// CheckSyntax parses an expression without resolving variables, so it can be
// used to validate guard/action expressions at publish time.
func CheckSyntax(src string) error {
	if strings.TrimSpace(src) == "" {
		return nil
	}
	tokens, err := tokenize(src)
	if err != nil {
		return err
	}
	p := &parser{tokens: tokens}
	if _, err := p.parseOr(); err != nil {
		return err
	}
	if p.peek().kind != tkEOF {
		return fmt.Errorf("unexpected token %q at %d", p.peek().val, p.peek().pos)
	}
	return nil
}

// EvalBool evaluates a guard expression and requires a boolean result.
func EvalBool(src string, vars map[string]interface{}) (bool, error) {
	if strings.TrimSpace(src) == "" {
		return true, nil
	}
	val, err := EvalExpression(src, vars)
	if err != nil {
		return false, err
	}
	b, ok := val.(bool)
	if !ok {
		return false, fmt.Errorf("guard expression must evaluate to bool, got %T", val)
	}
	return b, nil
}

func (p *parser) peek() token { return p.tokens[p.pos] }

func (p *parser) next() token {
	t := p.tokens[p.pos]
	p.pos++
	return t
}

func (p *parser) acceptOp(op string) bool {
	if t := p.peek(); t.kind == tkOp && t.val == op {
		p.pos++
		return true
	}
	return false
}

type node interface {
	eval(vars map[string]interface{}) (interface{}, error)
}

type literalNode struct{ value interface{} }

func (n literalNode) eval(map[string]interface{}) (interface{}, error) { return n.value, nil }

type varNode struct{ name string }

func (n varNode) eval(vars map[string]interface{}) (interface{}, error) {
	v, ok := vars[n.name]
	if !ok {
		return nil, fmt.Errorf("unknown variable %q", n.name)
	}
	return v, nil
}

type unaryNode struct {
	op      string
	operand node
}

func (n unaryNode) eval(vars map[string]interface{}) (interface{}, error) {
	v, err := n.operand.eval(vars)
	if err != nil {
		return nil, err
	}
	if n.op == "!" {
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("! requires bool, got %T", v)
		}
		return !b, nil
	}
	num, ok := toNumber(v)
	if !ok {
		return nil, fmt.Errorf("unary - requires number, got %T", v)
	}
	return -num, nil
}

type binaryNode struct {
	op    string
	left  node
	right node
}

func (n binaryNode) eval(vars map[string]interface{}) (interface{}, error) {
	left, err := n.left.eval(vars)
	if err != nil {
		return nil, err
	}
	right, err := n.right.eval(vars)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "&&", "||":
		return logicalOp(n.op, left, right)
	case "==", "!=":
		eq := equals(left, right)
		if n.op == "!=" {
			eq = !eq
		}
		return eq, nil
	case "<", ">", "<=", ">=":
		return compare(n.op, left, right)
	default:
		return arith(n.op, left, right)
	}
}

func (p *parser) parseOr() (node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.acceptOp("||") {
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = binaryNode{"||", left, right}
	}
	return left, nil
}

func (p *parser) parseAnd() (node, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.acceptOp("&&") {
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = binaryNode{"&&", left, right}
	}
	return left, nil
}

func (p *parser) parseEquality() (node, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.kind != tkOp || (t.val != "==" && t.val != "!=") {
			return left, nil
		}
		p.next()
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = binaryNode{t.val, left, right}
	}
}

func (p *parser) parseComparison() (node, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.kind != tkOp || (t.val != "<" && t.val != ">" && t.val != "<=" && t.val != ">=") {
			return left, nil
		}
		p.next()
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		left = binaryNode{t.val, left, right}
	}
}

func (p *parser) parseAdditive() (node, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.kind != tkOp || (t.val != "+" && t.val != "-") {
			return left, nil
		}
		p.next()
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = binaryNode{t.val, left, right}
	}
}

func (p *parser) parseMultiplicative() (node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if t.kind != tkOp || (t.val != "*" && t.val != "/") {
			return left, nil
		}
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = binaryNode{t.val, left, right}
	}
}

func (p *parser) parseUnary() (node, error) {
	t := p.peek()
	if t.kind == tkOp && (t.val == "!" || t.val == "-") {
		p.next()
		operand, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unaryNode{t.val, operand}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (node, error) {
	t := p.next()
	switch t.kind {
	case tkNumber:
		n, err := strconv.ParseFloat(t.val, 64)
		if err != nil {
			return nil, fmt.Errorf("bad number %q", t.val)
		}
		return literalNode{n}, nil
	case tkString:
		return literalNode{t.val}, nil
	case tkIdent:
		switch t.val {
		case "true":
			return literalNode{true}, nil
		case "false":
			return literalNode{false}, nil
		}
		return varNode{t.val}, nil
	case tkOp:
		if t.val == "(" {
			v, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			if !p.acceptOp(")") {
				return nil, fmt.Errorf("missing closing parenthesis")
			}
			return v, nil
		}
	}
	return nil, fmt.Errorf("unexpected token %q at %d", t.val, t.pos)
}

func toNumber(v interface{}) (float64, bool) {
	n, ok := v.(float64)
	return n, ok
}

func arith(op string, a, b interface{}) (interface{}, error) {
	if op == "+" {
		if as, ok := a.(string); ok {
			if bs, ok := b.(string); ok {
				return as + bs, nil
			}
		}
	}
	an, ok1 := toNumber(a)
	bn, ok2 := toNumber(b)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("operator %q needs numbers (got %T, %T)", op, a, b)
	}
	switch op {
	case "+":
		return an + bn, nil
	case "-":
		return an - bn, nil
	case "*":
		return an * bn, nil
	case "/":
		if bn == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		return an / bn, nil
	}
	return nil, fmt.Errorf("unknown operator %q", op)
}

func logicalOp(op string, a, b interface{}) (interface{}, error) {
	ab, ok1 := a.(bool)
	bb, ok2 := b.(bool)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("operator %q needs booleans (got %T, %T)", op, a, b)
	}
	if op == "&&" {
		return ab && bb, nil
	}
	return ab || bb, nil
}

func equals(a, b interface{}) bool {
	return fmt.Sprint(a) == fmt.Sprint(b) &&
		(fmt.Sprintf("%T", a) == fmt.Sprintf("%T", b) || isNumericPair(a, b))
}

func isNumericPair(a, b interface{}) bool {
	_, oka := toNumber(a)
	_, okb := toNumber(b)
	return oka && okb
}

func compare(op string, a, b interface{}) (interface{}, error) {
	an, ok1 := toNumber(a)
	bn, ok2 := toNumber(b)
	if ok1 && ok2 {
		switch op {
		case "<":
			return an < bn, nil
		case ">":
			return an > bn, nil
		case "<=":
			return an <= bn, nil
		case ">=":
			return an >= bn, nil
		}
	}
	as, ok1 := a.(string)
	bs, ok2 := b.(string)
	if ok1 && ok2 {
		switch op {
		case "<":
			return as < bs, nil
		case ">":
			return as > bs, nil
		case "<=":
			return as <= bs, nil
		case ">=":
			return as >= bs, nil
		}
	}
	return nil, fmt.Errorf("cannot compare %T and %T with %q", a, b, op)
}
