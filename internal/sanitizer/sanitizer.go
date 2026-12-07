// Package sanitizer turns Office-flavored clipboard HTML into a safe HTML
// fragment that can be embedded into an editor without script execution or
// dangerous styles.
package sanitizer

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Stats summarizes what the sanitizer encountered.
type Stats struct {
	ElementsKept      int `json:"elementsKept"`
	ElementsDropped   int `json:"elementsDropped"`
	AttributesRemoved int `json:"attributesRemoved"`
	StyleDeclsKept    int `json:"styleDeclsKept"`
	StyleDeclsRemoved int `json:"styleDeclsRemoved"`
	CommentsRemoved   int `json:"commentsRemoved"`
	Headings          int `json:"headings"`
	Tables            int `json:"tables"`
	Images            int `json:"images"`
	ImagesBlocked     int `json:"imagesBlocked"`
	Annotations       int `json:"annotations"`
}

// Result is the sanitized fragment plus metadata.
type Result struct {
	HTML  string `json:"html"`
	Stats Stats  `json:"stats"`
	nodes []*html.Node
}

// Nodes returns the sanitized top-level nodes.
func (r Result) Nodes() []*html.Node { return r.nodes }

var allowedElements = map[string]bool{
	"a": true, "abbr": true, "address": true, "article": true, "aside": true,
	"b": true, "blockquote": true, "br": true, "caption": true, "cite": true,
	"code": true, "col": true, "colgroup": true, "dd": true, "del": true,
	"div": true, "dl": true, "dt": true, "em": true, "figcaption": true,
	"figure": true, "footer": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "hr": true, "i": true,
	"img": true, "ins": true, "kbd": true, "li": true, "mark": true, "nav": true,
	"ol": true, "p": true, "pre": true, "q": true, "s": true, "section": true,
	"small": true, "span": true, "strong": true, "sub": true, "sup": true,
	"table": true, "tbody": true, "td": true, "tfoot": true, "th": true,
	"thead": true, "time": true, "tr": true, "u": true, "ul": true, "font": true,
}

var headingTags = map[string]bool{
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

// dropElements are removed together with their children (scripts must never
// survive, even as text).
var dropElements = map[string]bool{
	"script": true, "noscript": true, "iframe": true, "object": true,
	"embed": true, "applet": true, "link": true, "meta": true, "title": true,
	"base": true, "form": true, "input": true, "button": true, "select": true,
	"textarea": true, "style": true, "template": true,
}

var commonAttrs = map[string]bool{
	"class": true, "title": true, "dir": true, "lang": true,
}

var urlAttrs = map[string]string{
	"href": "a", "src": "img",
}

var tagAttrs = map[string]map[string]bool{
	"a":          {"href": true, "target": true, "rel": true},
	"img":        {"src": true, "alt": true, "width": true, "height": true, "data-paste-src": true},
	"sup":        {"data-annotation-id": true},
	"aside":      {"data-annotation-id": true},
	"td":         {"colspan": true, "rowspan": true, "headers": true, "scope": true},
	"th":         {"colspan": true, "rowspan": true, "headers": true, "scope": true},
	"col":        {"span": true, "width": true},
	"colgroup":   {"span": true, "width": true},
	"table":      {"cellpadding": true, "cellspacing": true, "border": true, "summary": true},
	"ol":         {"start": true, "type": true},
	"li":         {"value": true},
	"time":       {"datetime": true},
	"q":          {"cite": true},
	"blockquote": {"cite": true},
	"font":       {"color": true, "face": true, "size": true},
}

var safeURLSchemes = map[string]bool{
	"http": true, "https": true, "mailto": true, "data": true, "tel": true,
}

// Sanitize parses an untrusted HTML fragment and returns a safe fragment.
func Sanitize(input string) Result {
	context := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(input), context)
	if err != nil {
		return Result{HTML: "", Stats: Stats{}}
	}
	return SanitizeNodes(nodes)
}

// SanitizeNodes cleans an already-parsed node list and renders it back.
func SanitizeNodes(nodes []*html.Node) Result {
	stats := Stats{}
	var out []*html.Node
	for _, node := range nodes {
		if cleaned := cleanNode(node, &stats); cleaned != nil {
			out = append(out, cleaned)
		}
	}

	var builder strings.Builder
	for _, node := range out {
		renderNode(&builder, node)
	}
	return Result{HTML: builder.String(), Stats: stats, nodes: out}
}

func cleanNode(node *html.Node, stats *Stats) *html.Node {
	switch node.Type {
	case html.TextNode:
		return &html.Node{Type: html.TextNode, Data: node.Data}
	case html.CommentNode, html.DoctypeNode:
		stats.CommentsRemoved++
		return nil
	case html.DocumentNode:
		return cleanChildren(node, stats)
	case html.ElementNode:
		return cleanElement(node, stats)
	default:
		return cleanChildren(node, stats)
	}
}

func cleanChildren(node *html.Node, stats *Stats) *html.Node {
	wrapper := &html.Node{Type: node.Type, Data: node.Data}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if cleaned := cleanNode(child, stats); cleaned != nil {
			wrapper.AppendChild(cleaned)
		}
	}
	return wrapper
}

// unwrapChildren returns a fragment holding only the cleaned children so the
// unknown (Office custom) tag itself disappears from the output.
func unwrapChildren(node *html.Node, stats *Stats) *html.Node {
	fragment := &html.Node{Type: html.DocumentNode}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if cleaned := cleanNode(child, stats); cleaned != nil {
			fragment.AppendChild(cleaned)
		}
	}
	return fragment
}

func cleanElement(node *html.Node, stats *Stats) *html.Node {
	tag := strings.ToLower(node.Data)

	if dropElements[tag] {
		stats.ElementsDropped++
		countSubtree(node, stats)
		return nil
	}

	// Office custom tags (o:..., w:..., v:...) and any other unknown tag:
	// unwrap so their safe text content is preserved.
	if !allowedElements[tag] {
		stats.ElementsDropped++
		return unwrapChildren(node, stats)
	}

	cleaned := &html.Node{Type: html.ElementNode, Data: tag}
	cleaned.Attr = filterAttributes(tag, node.Attr, stats)
	cleaned.DataAtom = atom.Lookup([]byte(tag))
	stats.ElementsKept++

	switch {
	case headingTags[tag]:
		stats.Headings++
	case tag == "table":
		stats.Tables++
	case tag == "img":
		stats.Images++
		if getAttr(cleaned, "src") == "" {
			stats.ImagesBlocked++
		}
	case tag == "a":
		ensureRelNoopener(cleaned)
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if safeChild := cleanNode(child, stats); safeChild != nil {
			cleaned.AppendChild(safeChild)
		}
	}
	return cleaned
}

func countSubtree(node *html.Node, stats *Stats) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode {
			stats.ElementsDropped++
		}
		if child.Type == html.CommentNode {
			stats.CommentsRemoved++
		}
		countSubtree(child, stats)
	}
}

func filterAttributes(tag string, attrs []html.Attribute, stats *Stats) []html.Attribute {
	allowed := map[string]bool{}
	for attr := range commonAttrs {
		allowed[attr] = true
	}
	for attr := range tagAttrs[tag] {
		allowed[attr] = true
	}

	var out []html.Attribute
	for _, attr := range attrs {
		name := strings.ToLower(attr.Key)
		value := attr.Val

		if strings.HasPrefix(name, "on") {
			stats.AttributesRemoved++
			continue
		}
		if name == "style" {
			filtered, report := FilterStyle(value)
			stats.StyleDeclsKept += report.Kept
			stats.StyleDeclsRemoved += report.Removed
			if filtered != "" {
				out = append(out, html.Attribute{Key: "style", Val: filtered})
			} else {
				stats.AttributesRemoved++
			}
			continue
		}
		if !allowed[name] {
			stats.AttributesRemoved++
			continue
		}
		if expectedTag, isURL := urlAttrs[name]; isURL && expectedTag == tag {
			if !safeURL(value) {
				stats.AttributesRemoved++
				continue
			}
		}
		out = append(out, html.Attribute{Key: name, Val: value})
	}
	return out
}

func safeURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, "?") || strings.HasPrefix(trimmed, ".") {
		return true
	}
	if i := strings.IndexByte(trimmed, ':'); i > 0 {
		scheme := strings.ToLower(trimmed[:i])
		if scheme == "data" {
			return strings.HasPrefix(strings.ToLower(trimmed), "data:image/")
		}
		if !safeURLSchemes[scheme] {
			return false
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Opaque != "" {
		return false
	}
	if parsed.Scheme == "" {
		return true
	}
	scheme := strings.ToLower(parsed.Scheme)
	return safeURLSchemes[scheme]
}

func ensureRelNoopener(node *html.Node) {
	if getAttr(node, "target") != "" && getAttr(node, "rel") == "" {
		node.Attr = append(node.Attr, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
	}
}

func getAttr(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}
