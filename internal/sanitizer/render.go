package sanitizer

import (
	"strings"

	"golang.org/x/net/html"
)

// renderNode serializes a single node. Known HTML elements use html.Render;
// unknown tags (Office custom tags whose atom is zero) are emitted as raw
// tokens so their text content is preserved when unwrapping.
func renderNode(builder *strings.Builder, node *html.Node) {
	if node.Type == html.DocumentNode {
		renderUnknown(builder, node)
		return
	}
	if node.Type == html.ElementNode && node.DataAtom == 0 {
		renderUnknown(builder, node)
		return
	}
	if err := html.Render(builder, node); err != nil {
		renderUnknown(builder, node)
	}
}

func renderUnknown(builder *strings.Builder, node *html.Node) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.TextNode {
			builder.WriteString(html.EscapeString(child.Data))
			continue
		}
		if child.Type != html.ElementNode {
			continue
		}
		if child.DataAtom == 0 {
			renderUnknown(builder, child)
			continue
		}
		if err := html.Render(builder, child); err != nil {
			renderUnknown(builder, child)
		}
	}
}
