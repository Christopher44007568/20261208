package cascade

import (
	"regexp"
	"strings"
)

// Rule is a parsed style rule (or at-rule such as @font-face).
type Rule struct {
	ID           string        `json:"id"`
	Label        string        `json:"label,omitempty"`
	AtRule       string        `json:"atRule,omitempty"`
	Selectors    []string      `json:"selectors"`
	SelectorRaw  string        `json:"selectorRaw"`
	Layer        string        `json:"layer,omitempty"`
	LayerIndex   int           `json:"layerIndex"`
	Decls        []Declaration `json:"declarations"`
	SourceOrder  int           `json:"sourceOrder"`
	Line         int           `json:"line"`
	Comment      string        `json:"comment,omitempty"`
	StylesheetID string        `json:"stylesheetId"`
	ResourceID   string        `json:"resourceId,omitempty"`
}

// ParsedStylesheet is the parser result.
type ParsedStylesheet struct {
	Rules  []*Rule
	Layers []Layer
}

type cssParser struct {
	src        string
	pos        int
	rules      []*Rule
	order      int
	layerIndex map[string]int
	layerOrder []string
	sheetID    string
	resourceID string
	idSeq      *int
}

var (
	reRuleMarker = regexp.MustCompile(`@id:\s*([A-Za-z0-9_-]+)`)
	reRuleTag    = regexp.MustCompile(`rule:\s*([A-Za-z0-9_.-]+)`)
)

// ParseCSS parses a CSS source. layerRegistry may be nil; layers encountered in
// the source are registered in declaration order.
func ParseCSS(src, sheetID, resourceID string) *ParsedStylesheet {
	p := &cssParser{
		src:        src,
		layerIndex: map[string]int{},
		sheetID:    sheetID,
		resourceID: resourceID,
	}
	seq := 0
	p.idSeq = &seq
	p.registerLayers(strings.Split("reset base components utilities", " ")) // default order if statement missing
	p.parseBlock("")
	layers := make([]Layer, 0, len(p.layerOrder))
	for i, name := range p.layerOrder {
		layers = append(layers, Layer{Name: name, Index: p.layerIndex[name], DeclaredAt: i})
	}
	return &ParsedStylesheet{Rules: p.rules, Layers: layers}
}

func (p *cssParser) registerLayer(name string) int {
	name = strings.TrimSpace(name)
	if name == "" {
		return -1
	}
	if idx, ok := p.layerIndex[name]; ok {
		return idx
	}
	idx := len(p.layerOrder)
	p.layerIndex[name] = idx
	p.layerOrder = append(p.layerOrder, name)
	return idx
}

func (p *cssParser) registerLayers(names []string) {
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			p.registerLayer(n)
		}
	}
}

func (p *cssParser) lineAt(pos int) int {
	if pos > len(p.src) {
		pos = len(p.src)
	}
	return strings.Count(p.src[:pos], "\n") + 1
}

// skipTrivia advances past whitespace and comments, returning comment text.
func (p *cssParser) skipTrivia() string {
	var comments []string
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			p.pos++
			continue
		}
		if strings.HasPrefix(p.src[p.pos:], "/*") {
			end := strings.Index(p.src[p.pos+2:], "*/")
			if end < 0 {
				comments = append(comments, p.src[p.pos+2:])
				p.pos = len(p.src)
				break
			}
			comments = append(comments, p.src[p.pos+2:p.pos+2+end])
			p.pos += 2 + end + 2
			continue
		}
		break
	}
	return strings.Join(comments, "\n")
}

// parseBlock parses rules until a closing brace or EOF. layer is the active layer.
func (p *cssParser) parseBlock(layer string) {
	pendingComment := ""
	for {
		comment := p.skipTrivia()
		if strings.TrimSpace(comment) != "" {
			pendingComment = comment
		}
		if p.pos >= len(p.src) {
			return
		}
		if p.src[p.pos] == '}' {
			p.pos++
			return
		}
		start := p.pos
		prelude := p.readPrelude()
		prelude = strings.TrimSpace(prelude)
		if prelude == "" {
			if p.pos < len(p.src) && p.src[p.pos] == ';' {
				p.pos++
			}
			pendingComment = ""
			continue
		}
		if strings.HasPrefix(prelude, "@") {
			p.parseAtRule(prelude, layer, pendingComment, start)
		} else if p.pos < len(p.src) && p.src[p.pos] == '{' {
			body := p.readBlockBody()
			p.addStyleRule(prelude, body, layer, pendingComment, start)
		} else if p.pos < len(p.src) && p.src[p.pos] == ';' {
			p.pos++
		}
		pendingComment = ""
	}
}

// readPrelude reads until {, }, ; at brace/paren depth zero.
func (p *cssParser) readPrelude() string {
	start := p.pos
	depth := 0
	inQuote := byte(0)
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			p.pos++
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '(':
			depth++
		case ')':
			depth--
		case '{', '}', ';':
			if depth == 0 {
				return p.src[start:p.pos]
			}
		}
		p.pos++
	}
	return p.src[start:p.pos]
}

// readBlockBody assumes current char is '{' and returns inner text, consuming '}'.
func (p *cssParser) readBlockBody() string {
	p.pos++ // consume {
	start := p.pos
	depth := 1
	inQuote := byte(0)
	for p.pos < len(p.src) && depth > 0 {
		c := p.src[p.pos]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			p.pos++
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				body := p.src[start:p.pos]
				p.pos++
				return body
			}
		}
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *cssParser) parseAtRule(prelude, layer, comment string, start int) {
	fields := strings.Fields(prelude)
	name := strings.TrimPrefix(fields[0], "@")
	arg := strings.TrimSpace(strings.TrimPrefix(prelude, fields[0]))
	if p.pos >= len(p.src) || p.src[p.pos] != '{' {
		// Statement at-rule (e.g. @layer a, b; @import ...;). Consume ';'.
		if p.pos < len(p.src) && p.src[p.pos] == ';' {
			p.pos++
		}
		if name == "layer" {
			for _, n := range SplitTopLevel(arg, ',') {
				p.registerLayer(strings.TrimSpace(n))
			}
		}
		return
	}
	body := p.readBlockBody()
	switch name {
	case "layer":
		layerName := strings.TrimSpace(arg)
		// Nested layer names like a.b are treated as the last segment.
		if idx := strings.LastIndex(layerName, "."); idx >= 0 {
			layerName = layerName[idx+1:]
		}
		p.registerLayer(layerName)
		// Parse inner rules with the new layer context via a child parser that
		// shares the layer registry and the global rule-id sequence.
		child := &cssParser{
			src: body, layerIndex: p.layerIndex, layerOrder: p.layerOrder,
			sheetID: p.sheetID, resourceID: p.resourceID, order: p.order, idSeq: p.idSeq,
		}
		child.parseBlock(layerName)
		p.rules = append(p.rules, child.rules...)
		p.order = child.order
		p.layerOrder = child.layerOrder
	case "font-face":
		decls := parseDeclarations(body, p.lineAt(start))
		r := &Rule{
			ID:           p.ruleID(),
			AtRule:       "font-face",
			Decls:        decls,
			SourceOrder:  p.order,
			Line:         p.lineAt(start),
			Comment:      cleanComment(comment),
			StylesheetID: p.sheetID,
			ResourceID:   p.resourceID,
		}
		p.order++
		p.rules = append(p.rules, r)
	default:
		// Conditional/group at-rules (@media, @supports, ...): recurse into body
		// preserving the current layer context.
		child := &cssParser{
			src: body, layerIndex: p.layerIndex, layerOrder: p.layerOrder,
			sheetID: p.sheetID, resourceID: p.resourceID, order: p.order, idSeq: p.idSeq,
		}
		child.parseBlock(layer)
		p.rules = append(p.rules, child.rules...)
		p.order = child.order
		p.layerOrder = child.layerOrder
	}
}

func (p *cssParser) ruleID() string {
	*p.idSeq++
	return "r" + itoa(*p.idSeq)
}

func (p *cssParser) addStyleRule(selectorRaw, body, layer, comment string, start int) {
	selectors := SplitTopLevel(selectorRaw, ',')
	if len(selectors) == 0 {
		return
	}
	id := ""
	label := ""
	if m := reRuleMarker.FindStringSubmatch(comment); len(m) == 2 {
		id = m[1]
	}
	if m := reRuleTag.FindStringSubmatch(comment); len(m) == 2 {
		label = m[1]
	}
	clean := cleanComment(comment)
	if label == "" {
		label = firstCommentLine(clean)
	}
	if id == "" && label != "" && reRuleTag.MatchString(comment) {
		id = label
	}
	if id == "" {
		id = p.ruleID()
	}
	li := -1
	if layer != "" {
		li = p.registerLayer(layer)
	}
	decls := parseDeclarations(body, p.lineAt(start))
	r := &Rule{
		ID:           id,
		Label:        label,
		Selectors:    selectors,
		SelectorRaw:  strings.TrimSpace(selectorRaw),
		Layer:        layer,
		LayerIndex:   li,
		Decls:        decls,
		SourceOrder:  p.order,
		Line:         p.lineAt(start),
		Comment:      clean,
		StylesheetID: p.sheetID,
		ResourceID:   p.resourceID,
	}
	p.order++
	p.rules = append(p.rules, r)
}

func cleanComment(c string) string {
	c = strings.ReplaceAll(c, "*/", "")
	lines := strings.Split(c, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "*"))
		if ln != "" {
			out = append(out, ln)
		}
	}
	return strings.Join(out, " ")
}

func firstCommentLine(c string) string {
	if c == "" {
		return ""
	}
	if i := strings.IndexAny(c, "。."); i > 0 && i < 40 {
		return strings.TrimSpace(c[:i])
	}
	if len(c) > 48 {
		return strings.TrimSpace(c[:48])
	}
	return c
}

// parseDeclarations splits a declaration body into Declaration values.
func parseDeclarations(body string, baseLine int) []Declaration {
	var decls []Declaration
	for _, chunk := range splitTopLevelSemicolons(stripCSSComments(body)) {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" || strings.HasPrefix(chunk, "@") {
			continue
		}
		colon := strings.Index(chunk, ":")
		if colon <= 0 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(chunk[:colon]))
		val := strings.TrimSpace(chunk[colon+1:])
		important := false
		low := strings.ToLower(val)
		if idx := strings.Index(low, "!important"); idx >= 0 {
			important = true
			val = strings.TrimSpace(val[:idx])
			val = strings.TrimRight(val, " \t")
		} else if strings.HasSuffix(low, "!important") {
			important = true
			val = strings.TrimSpace(val[:len(val)-len("!important")])
		}
		line := baseLine + strings.Count(body[:minInt(len(body), indexOfChunk(body, chunk))], "\n")
		decls = append(decls, Declaration{
			Property:  prop,
			RawValue:  strings.TrimSpace(val),
			Value:     strings.TrimSpace(val),
			Important: important,
			Line:      line,
		})
	}
	return decls
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func indexOfChunk(body, chunk string) int {
	if i := strings.Index(body, chunk); i >= 0 {
		return i
	}
	return 0
}

func splitTopLevelSemicolons(s string) []string {
	var parts []string
	var b strings.Builder
	depth := 0
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			b.WriteByte(c)
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
			b.WriteByte(c)
		case '(':
			depth++
			b.WriteByte(c)
		case ')':
			depth--
			b.WriteByte(c)
		case ';':
			if depth == 0 {
				parts = append(parts, b.String())
				b.Reset()
			} else {
				b.WriteByte(c)
			}
		default:
			b.WriteByte(c)
		}
	}
	if strings.TrimSpace(b.String()) != "" {
		parts = append(parts, b.String())
	}
	return parts
}

// stripCSSComments removes /* ... */ comments while respecting string literals.
func stripCSSComments(s string) string {
	var b strings.Builder
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			b.WriteByte(c)
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			b.WriteByte(c)
			continue
		}
		if strings.HasPrefix(s[i:], "/*") {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				break
			}
			i += 2 + end + 1
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
