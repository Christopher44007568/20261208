package sanitizer

import (
	"bytes"
	"encoding/xml"
	"strings"
)

var (
	escText = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;")
	escAttr = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
)

// xmlWriter serializes tokens while preserving original namespace prefixes
// and xmlns attributes verbatim. encoding/xml's Encoder re-emits namespace
// declarations on every descendant element, which bloats the document, so a
// small dedicated writer is used instead.
type xmlWriter struct {
	buf       *bytes.Buffer
	openStack []string
	// uriPrefix maps a namespace URI to the prefix bound by an xmlns attr.
	uriPrefix map[string]string
}

func newXMLWriter(buf *bytes.Buffer) *xmlWriter {
	return &xmlWriter{buf: buf, uriPrefix: map[string]string{}}
}

func (w *xmlWriter) writeStart(se xml.StartElement) {
	// Register prefix bindings declared on this element before serializing.
	for _, attr := range se.Attr {
		if attr.Name.Space == "xmlns" {
			w.uriPrefix[attr.Value] = attr.Name.Local
		}
	}
	q := w.qualified(se.Name)
	w.buf.WriteByte('<')
	w.buf.WriteString(q)
	for _, attr := range se.Attr {
		w.buf.WriteByte(' ')
		w.buf.WriteString(w.qualifiedAttr(attr.Name))
		w.buf.WriteString(`="`)
		w.buf.WriteString(escAttr.Replace(attr.Value))
		w.buf.WriteByte('"')
	}
	w.buf.WriteByte('>')
	w.openStack = append(w.openStack, q)
}

func (w *xmlWriter) writeEnd(name xml.Name) {
	q := w.qualified(name)
	if n := len(w.openStack); n > 0 && w.openStack[n-1] == q {
		// Convert an empty element into a self-closing tag.
		prefix := "<" + q
		content := w.buf.Bytes()
		start := bytes.LastIndex(content, []byte(prefix))
		if start >= 0 {
			tail := content[start:]
			if bytes.HasSuffix(tail, []byte(">")) &&
				bytes.Count(tail, []byte("<")) == 1 {
				w.buf.Truncate(w.buf.Len() - 1)
				w.buf.WriteString("/>")
				w.openStack = w.openStack[:n-1]
				return
			}
		}
	}
	w.buf.WriteString("</")
	w.buf.WriteString(q)
	w.buf.WriteByte('>')
	if n := len(w.openStack); n > 0 {
		w.openStack = w.openStack[:n-1]
	}
}

func (w *xmlWriter) writeText(text []byte) {
	w.buf.WriteString(escText.Replace(string(text)))
}

func (w *xmlWriter) qualified(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}
	if prefix, ok := w.uriPrefix[n.Space]; ok {
		return prefix + ":" + n.Local
	}
	return n.Local
}

func (w *xmlWriter) qualifiedAttr(n xml.Name) string {
	if n.Space == "xmlns" {
		return "xmlns:" + n.Local
	}
	return w.qualified(n)
}
