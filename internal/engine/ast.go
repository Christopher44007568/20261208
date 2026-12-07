package engine

// Statement is a rendered block-level node.
type Statement interface{ node() }

// TextNode emits raw (later sanitized) text.
type TextNode struct {
	Text string
	Line int
}

// VarNode emits an HTML-escaped expression result.
type VarNode struct {
	Expr Expr
	Line int
	Col  int
	Raw  string
}

// IfNode is an if / elseif* / else? chain.
type IfNode struct {
	Line     int
	Branches []IfBranch // at least one; the final branch may have Cond == nil (else)
}

// IfBranch is one conditional arm; nil Cond marks the else arm.
type IfBranch struct {
	Cond Expr
	Body []Statement
	Line int
}

// EachNode loops its body while binding VarName to each element of List.
type EachNode struct {
	Line    int
	HeadCol int
	VarName string
	List    Expr
	Body    []Statement
}

func (*TextNode) node() {}
func (*VarNode) node()  {}
func (*IfNode) node()   {}
func (*EachNode) node() {}

// Expr is an evaluated expression.
type Expr interface{ exprNode() }

type LiteralExpr struct {
	Value any // string, float64, bool, nil
}

type PathExpr struct {
	Name string
	Keys []string // dotted keys, e.g. user.name.first
}

type UnaryExpr struct {
	Op    string
	Inner Expr
	Line  int
	Col   int
	Raw   string
}

type BinaryExpr struct {
	Op          string
	Left, Right Expr
	Line        int
	Col         int
	Raw         string
}

func (*LiteralExpr) exprNode() {}
func (*PathExpr) exprNode()    {}
func (*UnaryExpr) exprNode()   {}
func (*BinaryExpr) exprNode()  {}
