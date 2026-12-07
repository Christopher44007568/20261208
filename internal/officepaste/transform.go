package officepaste

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func atomFor(tagName string) atom.Atom {
	return atom.Lookup([]byte(tagName))
}

var (
	headingClassRE = regexp.MustCompile(`(?i)Mso(?:Title|Heading(\d+))`)
	outlineLevelRE = regexp.MustCompile(`(?i)outline-level:\s*(\d+)`)
	commentStartRE = regexp.MustCompile(`(?i)^comment[_-]?start(?:[_\-]([\w-]+))?$`)
	commentEndRE   = regexp.MustCompile(`(?i)^comment[_-]?end(?:[_\-]([\w-]+))?$`)
	commentIDAttr  = regexp.MustCompile(`(?i)^comment[_-]?id$`)
)

// Parse transforms a raw clipboard fragment into normalized generic HTML.
func Parse(rawHTML string) TransformOutput {
	context := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(rawHTML), context)

	root := &html.Node{Type: html.ElementNode, Data: "body"}
	if err != nil {
		return TransformOutput{Root: root, Warnings: []string{"html parse failed: " + err.Error()}}
	}
	for _, node := range nodes {
		root.AppendChild(node)
	}

	out := TransformOutput{Root: root}
	collectComments(root, &out)
	walkTransform(root, &out)
	return out
}

func walkTransform(node *html.Node, out *TransformOutput) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walkTransform(child, out)
	}
	if node.Type != html.ElementNode {
		return
	}

	lowerTag := strings.ToLower(node.Data)
	switch {
	case lowerTag == "v:imagedata" || lowerTag == "imagedata":
		convertVMLImage(node)
	case lowerTag == "img":
		markImageSource(node)
	default:
		promoteHeading(node)
	}
}

// promoteHeading rewrites Office heading paragraphs (p/span/div carrying
// MsoTitle/MsoHeading classes or an outline-level style) into real h1-h6.
func promoteHeading(node *html.Node) {
	if !isPlainContainer(node.Data) {
		return
	}
	level := 0
	classValue := attrValue(node, "class")
	if match := headingClassRE.FindStringSubmatch(classValue); match != nil {
		if match[1] == "" {
			level = 1 // MsoTitle
		} else if n, err := strconv.Atoi(match[1]); err == nil {
			level = n + 1
		}
	}
	if level == 0 {
		if styleValue := attrValue(node, "style"); styleValue != "" {
			if match := outlineLevelRE.FindStringSubmatch(styleValue); match != nil {
				if n, err := strconv.Atoi(match[1]); err == nil {
					level = n
				}
			}
		}
	}
	if level <= 0 {
		return
	}
	if level > 6 {
		level = 6
	}
	tagName := "h" + strconv.Itoa(level)
	node.Data = tagName
	node.DataAtom = atomFor(tagName)
	removeClassAttr(node)
}

func removeClassAttr(node *html.Node) {
	filtered := node.Attr[:0]
	for _, attr := range node.Attr {
		if !strings.EqualFold(attr.Key, "class") {
			filtered = append(filtered, attr)
		}
	}
	node.Attr = filtered
}

func isPlainContainer(tag string) bool {
	switch strings.ToLower(tag) {
	case "p", "div", "span":
		return true
	}
	return false
}

// convertVMLImage turns <v:imagedata o:href="..."> into a normal <img>.
func convertVMLImage(node *html.Node) {
	source := attrValue(node, "o:href")
	if source == "" {
		source = attrValue(node, "src")
	}
	node.Data = "img"
	node.DataAtom = atomFor("img")
	node.Attr = nil
	if source != "" {
		node.Attr = append(node.Attr,
			html.Attribute{Key: "src", Val: source},
			html.Attribute{Key: "data-paste-src", Val: source},
		)
	}
}

// markImageSource keeps the original clipboard source on every image so the
// editor can show it in a placeholder when the resource fails to load.
func markImageSource(node *html.Node) {
	source := attrValue(node, "src")
	if source == "" {
		return
	}
	if attrValue(node, "data-paste-src") == "" {
		node.Attr = append(node.Attr, html.Attribute{Key: "data-paste-src", Val: source})
	}
}

// collectComments extracts Word comment bodies and converts inline range
// anchors into visible sup markers.
func collectComments(root *html.Node, out *TransformOutput) {
	type bodyEntry struct {
		id   string
		node *html.Node
	}
	var bodies []bodyEntry
	var anchors []*html.Node
	var references []struct {
		node *html.Node
		id   string
	}

	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			tag := strings.ToLower(node.Data)
			if tag == "a" {
				name := strings.ToLower(attrValue(node, "name"))
				if strings.HasPrefix(name, "_com_") ||
					commentStartRE.MatchString(name) || commentEndRE.MatchString(name) {
					anchors = append(anchors, node)
				}
			} else if commentID := wordCommentID(node); commentID != "" {
				class := strings.ToLower(attrValue(node, "class"))
				switch {
				case strings.Contains(class, "commentreference") ||
					strings.Contains(tag, "commentreference"):
					references = append(references, struct {
						node *html.Node
						id   string
					}{node, commentID})
				case strings.Contains(class, "commenttext") ||
					strings.Contains(tag, "comment"):
					bodies = append(bodies, bodyEntry{commentID, node})
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)

	for _, anchor := range anchors {
		convertAnchorMarker(anchor)
	}
	for _, ref := range references {
		convertReferenceSpan(ref.node, ref.id)
	}

	for _, entry := range bodies {
		annotation := Annotation{
			ID:     entry.id,
			Author: attrValue(entry.node, "o:author"),
			Date:   attrValue(entry.node, "o:date"),
			Text:   strings.TrimSpace(textContent(entry.node)),
		}
		out.Annotations = append(out.Annotations, annotation)

		aside := buildAnnotationAside(annotation)
		if entry.node.Parent != nil {
			entry.node.Parent.InsertBefore(aside, entry.node)
			entry.node.Parent.RemoveChild(entry.node)
		}
	}
}

func wordCommentID(node *html.Node) string {
	for _, attr := range node.Attr {
		name := strings.ToLower(attr.Key)
		if commentIDAttr.MatchString(name) {
			return attr.Val
		}
	}
	tag := strings.ToLower(node.Data)
	if strings.HasPrefix(tag, "o:") && strings.Contains(strings.ToLower(tag), "comment") {
		return attrValue(node, "id")
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && strings.EqualFold(child.Data, "a") {
			href := strings.TrimPrefix(attrValue(child, "href"), "#")
			if match := commentStartRE.FindStringSubmatch(href); match != nil && match[1] != "" {
				return match[1]
			}
			if strings.HasPrefix(strings.ToLower(href), "_com_") {
				return strings.TrimPrefix(href, "_com_")
			}
		}
	}
	return ""
}

func convertAnchorMarker(node *html.Node) {
	node.Data = "sup"
	node.DataAtom = atomFor("sup")
	node.Attr = nil
	node.Attr = append(node.Attr, html.Attribute{Key: "class", Val: "paste-annotation-ref"})
	if node.FirstChild == nil {
		node.AppendChild(&html.Node{Type: html.TextNode, Data: "[批注]"})
	}
}

func convertReferenceSpan(node *html.Node, id string) {
	node.Data = "sup"
	node.DataAtom = atomFor("sup")
	node.Attr = []html.Attribute{
		{Key: "class", Val: "paste-annotation-ref"},
		{Key: "data-annotation-id", Val: id},
	}
}

func buildAnnotationAside(annotation Annotation) *html.Node {
	aside := &html.Node{
		Type:     html.ElementNode,
		Data:     "aside",
		DataAtom: atomFor("aside"),
		Attr: []html.Attribute{
			{Key: "class", Val: "paste-annotation"},
			{Key: "data-annotation-id", Val: annotation.ID},
		},
	}
	label := &html.Node{Type: html.ElementNode, Data: "strong"}
	label.DataAtom = atomFor("strong")
	labelText := "批注"
	if annotation.Author != "" {
		labelText = "批注 · " + annotation.Author
	}
	label.AppendChild(&html.Node{Type: html.TextNode, Data: labelText})
	aside.AppendChild(label)
	aside.AppendChild(&html.Node{Type: html.TextNode, Data: "：" + annotation.Text})
	return aside
}

func attrValue(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func textContent(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			builder.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return builder.String()
}
