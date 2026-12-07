package engine

// Parse builds a statement tree from template source and returns located
// diagnostics for malformed control structures or expressions.
func Parse(src string) ([]Statement, error) {
	tokens, err := Lex(src)
	if err != nil {
		return nil, err
	}
	p := &blockParser{tokens: tokens, src: src}
	body, terminators, err := p.parseBlock(nil)
	if err != nil {
		return nil, err
	}
	if len(terminators) != 0 {
		t := terminators[0]
		return nil, syntaxError(t.Line, t.Col, t.Text,
			"unexpected "+t.kindName()+" without matching opening tag")
	}
	return body, nil
}

type blockParser struct {
	tokens []Token
	idx    int
	src    string
}

// parseBlock consumes statements until a terminator tag is reached. The
// returned terminators are the unconsumed control tags (endif/else/...).
func (p *blockParser) parseBlock(open *Token) ([]Statement, []Token, error) {
	var body []Statement
	for p.idx < len(p.tokens) {
		tok := p.tokens[p.idx]
		switch tok.Kind {
		case TokenText:
			body = append(body, &TextNode{Text: tok.Text, Line: tok.Line})
			p.idx++
		case TokenVar:
			expr, err := ParseExpr(tok.Text, lineCol{tok.Line, tok.Col})
			if err != nil {
				return nil, nil, err
			}
			body = append(body, &VarNode{Expr: expr, Line: tok.Line, Col: tok.Col, Raw: tok.Text})
			p.idx++
		case TokenIf:
			node, err := p.parseIf()
			if err != nil {
				return nil, nil, err
			}
			body = append(body, node)
		case TokenEach:
			node, err := p.parseEach()
			if err != nil {
				return nil, nil, err
			}
			body = append(body, node)
		default:
			// Terminating tag: leave it for the caller.
			return body, p.tokens[p.idx:], nil
		}
	}
	return body, nil, nil
}

func (p *blockParser) parseIf() (*IfNode, error) {
	head := p.tokens[p.idx]
	node := &IfNode{Line: head.Line}

	cond, err := ParseExpr(head.Text, lineCol{head.Line, head.Col})
	if err != nil {
		return nil, err
	}
	p.idx++
	body, terms, err := p.parseBlock(&head)
	if err != nil {
		return nil, err
	}
	node.Branches = append(node.Branches, IfBranch{Cond: cond, Body: body, Line: head.Line})

	for {
		if len(terms) == 0 {
			return nil, syntaxError(head.Line, head.Col, head.Text, "missing endif")
		}
		term := terms[0]
		switch term.Kind {
		case TokenEndIf:
			p.idx++ // consume endif
			return node, nil
		case TokenElseIf:
			elifCond, err := ParseExpr(term.Text, lineCol{term.Line, term.Col})
			if err != nil {
				return nil, err
			}
			p.idx++ // consume elseif tag
			elifBody, nextTerms, err := p.parseBlock(&head)
			if err != nil {
				return nil, err
			}
			node.Branches = append(node.Branches,
				IfBranch{Cond: elifCond, Body: elifBody, Line: term.Line})
			terms = nextTerms
		case TokenElse:
			p.idx++ // consume else
			elseBody, nextTerms, err := p.parseBlock(&head)
			if err != nil {
				return nil, err
			}
			node.Branches = append(node.Branches,
				IfBranch{Cond: nil, Body: elseBody, Line: term.Line})
		term:
			for {
				if len(nextTerms) == 0 {
					return nil, syntaxError(head.Line, head.Col, head.Text, "missing endif")
				}
				end := nextTerms[0]
				if end.Kind != TokenEndIf {
					return nil, syntaxError(end.Line, end.Col, end.Text,
						"unexpected "+end.kindName()+" inside if chain")
				}
				p.idx++ // consume endif
				break term
			}
			return node, nil
		default:
			return nil, syntaxError(term.Line, term.Col, term.Text,
				"unexpected "+term.kindName()+", expected elseif/else/endif")
		}
	}
}

func (p *blockParser) parseEach() (*EachNode, error) {
	head := p.tokens[p.idx]
	listExpr, err := ParseExpr(head.Text, lineCol{head.Line, head.Col})
	if err != nil {
		return nil, err
	}
	node := &EachNode{
		Line: head.Line, HeadCol: head.Col,
		VarName: head.VarName, List: listExpr,
	}
	p.idx++
	body, terms, err := p.parseBlock(&head)
	if err != nil {
		return nil, err
	}
	node.Body = body
	if len(terms) == 0 {
		return nil, syntaxError(head.Line, head.Col, head.Text, "missing endeach")
	}
	end := terms[0]
	if end.Kind != TokenEndEach {
		return nil, syntaxError(end.Line, end.Col, end.Text,
			"unexpected "+end.kindName()+", expected endeach")
	}
	if end.Text != "" {
		return nil, syntaxError(end.Line, end.Col, end.Text,
			"endeach takes no expression")
	}
	p.idx++ // consume endeach
	return node, nil
}

func (t Token) kindName() string {
	switch t.Kind {
	case TokenElse:
		return "else"
	case TokenElseIf:
		return "elseif"
	case TokenEndIf:
		return "endif"
	case TokenEach:
		return "each"
	case TokenEndEach:
		return "endeach"
	default:
		return "tag"
	}
}
