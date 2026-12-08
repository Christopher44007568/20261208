package cascade

import (
	"strconv"
	"strings"
)

// SimpleSelector is one selector token inside a compound (type, #id, .class,
// [attr], :pseudo).
type SimpleSelector struct {
	Kind          string // type | universal | id | class | attr | pseudo
	Name          string
	AttrOp        string // = ~= |= ^= $= *=
	AttrValue     string
	Pseudo        string // first-child | nth-child | not | is | where | root | ...
	NthA, NthB    int
	HasNth        bool
	Args          []*ComplexSelector
	PseudoElement bool
	Spec          Specificity
}

// Compound is a sequence of simple selectors with no combinator.
type Compound struct {
	Simples []SimpleSelector
	Spec    Specificity
}

// ComplexSelector is a full selector with combinators.
type ComplexSelector struct {
	Raw              string
	Compounds        []Compound
	Combinators      []string // " " (descendant), ">", "+", "~"
	Spec             Specificity
	HasPseudoElement bool
}

// SplitTopLevel splits a selector list on commas outside (), [], quotes.
func SplitTopLevel(s string, sep byte) []string {
	var parts []string
	var b strings.Builder
	depthParen, depthBracket := 0, 0
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			b.WriteByte(c)
			if c == inQuote && s[i-1] != '\\' {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
			b.WriteByte(c)
		case '(':
			depthParen++
			b.WriteByte(c)
		case ')':
			depthParen--
			b.WriteByte(c)
		case '[':
			depthBracket++
			b.WriteByte(c)
		case ']':
			depthBracket--
			b.WriteByte(c)
		case sep:
			if depthParen == 0 && depthBracket == 0 {
				if t := strings.TrimSpace(b.String()); t != "" {
					parts = append(parts, t)
				}
				b.Reset()
			} else {
				b.WriteByte(c)
			}
		default:
			b.WriteByte(c)
		}
	}
	if t := strings.TrimSpace(b.String()); t != "" {
		parts = append(parts, t)
	}
	return parts
}

// ParseSelector parses one complex selector (no top-level comma).
func ParseSelector(raw string) *ComplexSelector {
	raw = strings.TrimSpace(raw)
	cs := &ComplexSelector{Raw: raw}
	if raw == "" {
		return cs
	}
	// Split into compounds while recording combinators.
	var compounds []Compound
	var combinators []string
	i := 0
	n := len(raw)
	for i < n {
		for i < n && raw[i] == ' ' {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n {
			c := raw[i]
			if c == '(' || c == '[' {
				close := byte(')')
				if c == '[' {
					close = ']'
				}
				depth := 1
				i++
				for i < n && depth > 0 {
					if raw[i] == c {
						depth++
					} else if raw[i] == close {
						depth--
					}
					i++
				}
				continue
			}
			if c == ' ' || c == '>' || c == '+' || c == '~' {
				break
			}
			i++
		}
		chunk := raw[start:i]
		comp := parseCompound(chunk)
		compounds = append(compounds, comp)
		// Read combinator.
		j := i
		for j < n && raw[j] == ' ' {
			j++
		}
		if j < n && (raw[j] == '>' || raw[j] == '+' || raw[j] == '~') {
			combinators = append(combinators, string(raw[j]))
			i = j + 1
			for i < n && raw[i] == ' ' {
				i++
			}
		} else if j > i {
			combinators = append(combinators, " ")
			i = j
		}
	}
	cs.Compounds = compounds
	cs.Combinators = combinators
	for _, c := range compounds {
		cs.Spec = addSpec(cs.Spec, c.Spec)
		for _, sm := range c.Simples {
			if sm.PseudoElement {
				cs.HasPseudoElement = true
			}
		}
	}
	return cs
}

func addSpec(a, b Specificity) Specificity {
	return Specificity{a[0] + b[0], a[1] + b[1], a[2] + b[2], a[3] + b[3]}
}

func parseCompound(chunk string) Compound {
	c := Compound{}
	i := 0
	for i < len(chunk) {
		switch chunk[i] {
		case '#':
			start := i + 1
			i++
			for i < len(chunk) && isNameChar(chunk[i]) {
				i++
			}
			name := chunk[start:i]
			sm := SimpleSelector{Kind: "id", Name: name, Spec: Specificity{0, 1, 0, 0}}
			c.Simples = append(c.Simples, sm)
			c.Spec = addSpec(c.Spec, sm.Spec)
		case '.':
			start := i + 1
			i++
			for i < len(chunk) && isNameChar(chunk[i]) {
				i++
			}
			name := chunk[start:i]
			sm := SimpleSelector{Kind: "class", Name: name, Spec: Specificity{0, 0, 1, 0}}
			c.Simples = append(c.Simples, sm)
			c.Spec = addSpec(c.Spec, sm.Spec)
		case '*':
			i++
			sm := SimpleSelector{Kind: "universal"}
			c.Simples = append(c.Simples, sm)
		case '[':
			end := strings.IndexByte(chunk[i:], ']')
			if end < 0 {
				i = len(chunk)
				continue
			}
			inner := chunk[i+1 : i+end]
			i += end + 1
			sm := parseAttrSimple(inner)
			c.Simples = append(c.Simples, sm)
			c.Spec = addSpec(c.Spec, sm.Spec)
		case ':':
			pseudo, consumed, sm := parsePseudo(chunk, i)
			i += consumed
			c.Simples = append(c.Simples, sm)
			c.Spec = addSpec(c.Spec, sm.Spec)
			_ = pseudo
		default:
			start := i
			for i < len(chunk) && isNameChar(chunk[i]) {
				i++
			}
			name := chunk[start:i]
			if name == "" {
				i++
				continue
			}
			sm := SimpleSelector{Kind: "type", Name: strings.ToLower(name), Spec: Specificity{0, 0, 0, 1}}
			c.Simples = append(c.Simples, sm)
			c.Spec = addSpec(c.Spec, sm.Spec)
		}
	}
	return c
}

func isNameChar(b byte) bool {
	return b == '-' || b == '_' || b == '\\' ||
		(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') ||
		b >= 0x80
}

func parseAttrSimple(inner string) SimpleSelector {
	inner = strings.TrimSpace(inner)
	sm := SimpleSelector{Kind: "attr", Spec: Specificity{0, 0, 1, 0}}
	ops := []string{"~=", "|=", "^=", "$=", "*=", "="}
	opAt := -1
	op := ""
	for _, o := range ops {
		if idx := strings.Index(inner, o); idx >= 0 {
			opAt = idx
			op = o
			break
		}
	}
	if opAt < 0 {
		sm.Name = strings.TrimSpace(inner)
		return sm
	}
	sm.Name = strings.TrimSpace(inner[:opAt])
	sm.AttrOp = op
	val := strings.TrimSpace(inner[opAt+len(op):])
	val = strings.Trim(val, `"'`)
	sm.AttrValue = val
	return sm
}

func parsePseudo(chunk string, i int) (string, int, SimpleSelector) {
	double := i+1 < len(chunk) && chunk[i+1] == ':'
	start := i + 1
	if double {
		start = i + 2
	}
	j := start
	for j < len(chunk) && (isNameChar(chunk[j]) || chunk[j] == '-') {
		j++
	}
	name := strings.ToLower(chunk[start:j])
	sm := SimpleSelector{Pseudo: name, PseudoElement: double}
	consumed := j - i
	if j < len(chunk) && chunk[j] == '(' {
		depth := 1
		k := j + 1
		for k < len(chunk) && depth > 0 {
			if chunk[k] == '(' {
				depth++
			} else if chunk[k] == ')' {
				depth--
			}
			k++
		}
		arg := chunk[j+1 : k-1]
		consumed = k - i
		switch name {
		case "nth-child", "nth-of-type":
			sm.Kind = "pseudo"
			sm.HasNth = true
			a, b := parseNth(arg)
			sm.NthA, sm.NthB = a, b
			sm.Spec = Specificity{0, 0, 1, 0}
		case "not", "is":
			sm.Kind = "pseudo"
			for _, part := range SplitTopLevel(arg, ',') {
				sm.Args = append(sm.Args, ParseSelector(part))
			}
			best := Specificity{}
			for _, a := range sm.Args {
				if a.Spec.Compare(best) > 0 {
					best = a.Spec
				}
			}
			sm.Spec = best
		case "where":
			sm.Kind = "pseudo"
			for _, part := range SplitTopLevel(arg, ',') {
				sm.Args = append(sm.Args, ParseSelector(part))
			}
			sm.Spec = Specificity{}
		default:
			sm.Kind = "pseudo"
			sm.AttrValue = strings.TrimSpace(arg)
			sm.Spec = Specificity{0, 0, 1, 0}
		}
	} else {
		sm.Kind = "pseudo"
		if double {
			sm.Spec = Specificity{0, 0, 0, 1}
		} else if name == "root" {
			sm.Spec = Specificity{0, 1, 0, 0}
		} else {
			sm.Spec = Specificity{0, 0, 1, 0}
		}
	}
	return name, consumed, sm
}

func parseNth(arg string) (int, int) {
	arg = strings.TrimSpace(strings.ToLower(arg))
	if arg == "odd" {
		return 2, 1
	}
	if arg == "even" {
		return 2, 0
	}
	if strings.Contains(arg, "n") {
		parts := strings.SplitN(arg, "n", 2)
		aStr := strings.TrimSpace(parts[0])
		a := 1
		if aStr != "" && aStr != "-" && aStr != "+" {
			a, _ = strconv.Atoi(aStr)
		} else if aStr == "-" {
			a = -1
		}
		b := 0
		if len(parts) == 2 {
			rest := strings.TrimSpace(parts[1])
			rest = strings.TrimPrefix(rest, "+")
			if rest != "" {
				b, _ = strconv.Atoi(rest)
			}
		}
		return a, b
	}
	b, _ := strconv.Atoi(arg)
	return 0, b
}

// DOMIndex provides parent/sibling traversal for matching.
type DOMIndex struct {
	Nodes  map[string]*Node
	Parent map[string]*Node
	Root   *Node
}

func BuildIndex(root *Node) *DOMIndex {
	idx := &DOMIndex{Nodes: map[string]*Node{}, Parent: map[string]*Node{}}
	var walk func(n *Node, parent *Node)
	walk = func(n *Node, parent *Node) {
		idx.Nodes[n.ID] = n
		idx.Root = root
		if parent != nil {
			idx.Parent[n.ID] = parent
			n.ParentID = parent.ID
		}
		for _, c := range n.Children {
			walk(c, n)
		}
	}
	walk(root, nil)
	return idx
}

func (idx *DOMIndex) Match(cs *ComplexSelector, n *Node) bool {
	if cs.HasPseudoElement || len(cs.Compounds) == 0 {
		return false
	}
	if !matchCompound(cs.Compounds[len(cs.Compounds)-1], n, idx) {
		return false
	}
	cur := n
	for ci := len(cs.Compounds) - 2; ci >= 0; ci-- {
		comb := cs.Combinators[ci] // combinator between compound ci and ci+1
		want := cs.Compounds[ci]
		switch comb {
		case ">":
			p := idx.Parent[cur.ID]
			if p == nil || !matchCompound(want, p, idx) {
				return false
			}
			cur = p
		case "+":
			sib := previousElementSibling(cur, idx)
			if sib == nil || !matchCompound(want, sib, idx) {
				return false
			}
			cur = sib
		case "~":
			p := idx.Parent[cur.ID]
			if p == nil {
				return false
			}
			ok := false
			for _, sib := range p.Children {
				if sib.ID == cur.ID {
					break
				}
				if matchCompound(want, sib, idx) {
					ok = true
					break
				}
			}
			if !ok {
				return false
			}
			// continue matching from the parent context for earlier compounds
			cur = p
		default: // descendant
			p := idx.Parent[cur.ID]
			matched := false
			for p != nil {
				if matchCompound(want, p, idx) {
					matched = true
					cur = p
					break
				}
				p = idx.Parent[p.ID]
			}
			if !matched {
				return false
			}
		}
	}
	return true
}

func previousElementSibling(n *Node, idx *DOMIndex) *Node {
	p := idx.Parent[n.ID]
	if p == nil {
		return nil
	}
	for i, c := range p.Children {
		if c.ID == n.ID && i > 0 {
			return p.Children[i-1]
		}
	}
	return nil
}

func matchCompound(c Compound, n *Node, idx *DOMIndex) bool {
	for _, sm := range c.Simples {
		if !matchSimple(sm, n, idx) {
			return false
		}
	}
	return true
}

func matchSimple(sm SimpleSelector, n *Node, idx *DOMIndex) bool {
	classes := classList(n)
	switch sm.Kind {
	case "type":
		return strings.EqualFold(n.Tag, sm.Name)
	case "universal":
		return true
	case "id":
		return n.Attrs["id"] == sm.Name
	case "class":
		for _, c := range classes {
			if c == sm.Name {
				return true
			}
		}
		return false
	case "attr":
		av, ok := n.Attrs[sm.Name]
		if !ok {
			// attributes are lower-cased in our DOM model
			av, ok = n.Attrs[strings.ToLower(sm.Name)]
		}
		if !ok {
			return false
		}
		if sm.AttrOp == "" {
			return true
		}
		switch sm.AttrOp {
		case "=":
			return av == sm.AttrValue
		case "~=":
			for _, t := range strings.Fields(av) {
				if t == sm.AttrValue {
					return true
				}
			}
			return false
		case "|=":
			return av == sm.AttrValue || strings.HasPrefix(av, sm.AttrValue+"-")
		case "^=":
			return strings.HasPrefix(av, sm.AttrValue)
		case "$=":
			return strings.HasSuffix(av, sm.AttrValue)
		case "*=":
			return strings.Contains(av, sm.AttrValue)
		}
		return false
	case "pseudo":
		return matchPseudo(sm, n, idx, classes)
	}
	return false
}

func matchPseudo(sm SimpleSelector, n *Node, idx *DOMIndex, classes []string) bool {
	switch sm.Pseudo {
	case "root":
		return idx.Root != nil && n.ID == idx.Root.ID
	case "first-child":
		p := idx.Parent[n.ID]
		return p != nil && len(p.Children) > 0 && p.Children[0].ID == n.ID
	case "last-child":
		p := idx.Parent[n.ID]
		return p != nil && len(p.Children) > 0 && p.Children[len(p.Children)-1].ID == n.ID
	case "nth-child":
		p := idx.Parent[n.ID]
		if p == nil {
			return false
		}
		pos := 0
		for i, c := range p.Children {
			if c.ID == n.ID {
				pos = i + 1
				break
			}
		}
		if sm.NthA == 0 {
			return pos == sm.NthB
		}
		return (pos-sm.NthB)%sm.NthA == 0 && pos >= sm.NthB
	case "not", "is":
		for _, arg := range sm.Args {
			if idx.Match(arg, n) {
				return true
			}
		}
		return false
	case "where":
		for _, arg := range sm.Args {
			if idx.Match(arg, n) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func classList(n *Node) []string {
	if n.Attrs == nil {
		return nil
	}
	return strings.Fields(n.Attrs["class"])
}
