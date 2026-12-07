package expr

import (
	"fmt"
	"strconv"
)

// Node is an immutable expression AST node.
type Node interface{ nodeMarker() }

type LiteralNode struct{ Value Value }
type VariableNode struct{ Name string }
type UnaryNode struct {
	Op   string
	Expr Node
}
type BinaryNode struct {
	Op       string
	LHS, RHS Node
}

func (LiteralNode) nodeMarker()  {}
func (VariableNode) nodeMarker() {}
func (UnaryNode) nodeMarker()    {}
func (BinaryNode) nodeMarker()   {}

// Parse compiles a condition or value expression.
func Parse(src string) (Node, error) {
	tokens, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	node, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tkEOF {
		return nil, fmt.Errorf("位置 %d: 表达式尾部存在多余内容", p.peek().pos)
	}
	return node, nil
}

type parser struct {
	tokens []token
	pos    int
}

func (p *parser) peek() token { return p.tokens[p.pos] }

func (p *parser) advance() token {
	t := p.tokens[p.pos]
	p.pos++
	return t
}

func (p *parser) expectOp(op string) error {
	t := p.peek()
	if t.kind != tkOp || t.val != op {
		return fmt.Errorf("位置 %d: 期望运算符 %q", t.pos, op)
	}
	p.advance()
	return nil
}

// or = and ("||" and)*
func (p *parser) parseOr() (Node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tkOp && p.peek().val == "||" {
		op := p.advance()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op.val, LHS: left, RHS: right}
	}
	return left, nil
}

// and = comparison ("&&" comparison)*
func (p *parser) parseAnd() (Node, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tkOp && p.peek().val == "&&" {
		op := p.advance()
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op.val, LHS: left, RHS: right}
	}
	return left, nil
}

var compareOps = map[string]bool{
	">": true, "<": true, ">=": true, "<=": true, "==": true, "!=": true,
}

// comparison = additive (compare-op additive)*
func (p *parser) parseComparison() (Node, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tkOp && compareOps[p.peek().val] {
		op := p.advance()
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op.val, LHS: left, RHS: right}
	}
	return left, nil
}

// additive = multiplicative (("+" | "-") multiplicative)*
func (p *parser) parseAdditive() (Node, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tkOp && (p.peek().val == "+" || p.peek().val == "-") {
		op := p.advance()
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op.val, LHS: left, RHS: right}
	}
	return left, nil
}

// multiplicative = unary (("*" | "/") unary)*
func (p *parser) parseMultiplicative() (Node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tkOp && (p.peek().val == "*" || p.peek().val == "/") {
		op := p.advance()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = BinaryNode{Op: op.val, LHS: left, RHS: right}
	}
	return left, nil
}

// unary = ("!" | "-") unary | primary
func (p *parser) parseUnary() (Node, error) {
	if p.peek().kind == tkOp && (p.peek().val == "!" || p.peek().val == "-") {
		op := p.advance()
		inner, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return UnaryNode{Op: op.val, Expr: inner}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (Node, error) {
	t := p.peek()
	switch t.kind {
	case tkNumber:
		p.advance()
		n, err := strconv.ParseFloat(t.val, 64)
		if err != nil {
			return nil, fmt.Errorf("位置 %d: 数字格式错误", t.pos)
		}
		return LiteralNode{Value: Number(n)}, nil
	case tkString:
		p.advance()
		return LiteralNode{Value: String(t.val)}, nil
	case tkIdent:
		p.advance()
		switch t.val {
		case "true":
			return LiteralNode{Value: Bool(true)}, nil
		case "false":
			return LiteralNode{Value: Bool(false)}, nil
		}
		return VariableNode{Name: t.val}, nil
	case tkOp:
		if t.val == "(" {
			p.advance()
			inner, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			if err := p.expectOp(")"); err != nil {
				return nil, err
			}
			return inner, nil
		}
	}
	return nil, fmt.Errorf("位置 %d: 意外的符号 %q", t.pos, t.val)
}
