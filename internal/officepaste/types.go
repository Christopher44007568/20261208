// Package officepaste understands the extra markup Office apps put on the
// clipboard (Word/Excel/PowerPoint): Mso style classes, comment ranges and
// VML images, and turns it into generic HTML before sanitization.
package officepaste

import "golang.org/x/net/html"

// Annotation is a Word comment or reviewer note found in the pasted document.
type Annotation struct {
	ID     string `json:"id"`
	Author string `json:"author,omitempty"`
	Date   string `json:"date,omitempty"`
	Text   string `json:"text"`
	Anchor string `json:"anchor,omitempty"`
}

// TransformOutput is the normalized HTML plus structured Office metadata.
type TransformOutput struct {
	Root        *html.Node
	Annotations []Annotation
	Warnings    []string
}
