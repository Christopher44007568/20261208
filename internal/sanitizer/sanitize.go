package sanitizer

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// dropSubtreeElements are removed together with every descendant node.
var dropSubtreeElements = map[string]bool{
	"script": true,
}

// urlAttributes are inspected for external or dangerous URL references.
var urlAttributes = map[string]bool{
	"href": true, "src": true, "xlink:href": true, "action": true,
	"data": true, "formaction": true, "poster": true, "background": true,
	"cite": true, "longdesc": true, "profile": true, "manifest": true,
	"ping": true, "usemap": true,
}

// Sanitize performs the quarantine checks and returns the cleaned SVG.
//
// It verifies structural validity (well-formed XML with an svg root), then
// removes scripts, event handlers, external references and unsafe CSS while
// preserving geometry such as viewBox so zoom and pan stay intact. The input
// bytes are never modified.
func Sanitize(input []byte) Result {
	res := Result{Findings: []Finding{}}
	dec := xml.NewDecoder(bytes.NewReader(input))
	dec.Strict = true

	var out bytes.Buffer
	writer := newXMLWriter(&out)

	depth := 0
	skipDepth := -1  // subtree currently being dropped, -1 when not dropping
	styleDepth := -1 // innermost <style> element depth
	rootSeen := false

	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return reject(&res, "malformed XML: "+err.Error())
		}

		switch t := tok.(type) {
		case xml.Directive:
			text := string(t)
			upper := strings.ToUpper(text)
			if strings.Contains(upper, "ENTITY") {
				return reject(&res, "DOCTYPE entity declarations are not allowed")
			}
			res.add(Finding{Code: "doctype_removed", Severity: "info",
				Detail: "DOCTYPE directive dropped"})
			continue

		case xml.ProcInst:
			sev := "info"
			code := "proc_inst_removed"
			if strings.EqualFold(t.Target, "xml-stylesheet") {
				sev, code = "danger", "external_stylesheet"
			}
			res.add(Finding{Code: code, Severity: sev, Target: t.Target,
				Detail: "processing instruction dropped"})
			continue

		case xml.Comment:
			res.add(Finding{Code: "comment_removed", Severity: "info",
				Detail: "XML comment dropped"})
			continue

		case xml.StartElement:
			if skipDepth >= 0 {
				depth++
				continue
			}
			depth++
			local := strings.ToLower(t.Name.Local)
			if !rootSeen {
				rootSeen = true
				if local != "svg" {
					return reject(&res, "root element must be <svg>, got <"+t.Name.Local+">")
				}
			}
			if dropSubtreeElements[local] {
				skipDepth = depth
				res.add(Finding{Code: "script_removed", Severity: "danger",
					Element: local, Detail: "script element and its subtree dropped"})
				continue
			}
			if local == "foreignobject" {
				res.HasForeignObject = true
				res.add(Finding{Code: "foreignobject_scrubbed", Severity: "info",
					Element: local,
					Detail:  "foreignObject subtree checked for scripts, events and external references"})
			}
			if local == "style" {
				styleDepth = depth
			}
			cleanAttrs := res.scrubAttributes(local, t.Attr)
			writer.writeStart(xml.StartElement{Name: t.Name, Attr: cleanAttrs})

		case xml.EndElement:
			emit := skipDepth < 0
			if skipDepth == depth {
				skipDepth = -1
				emit = false
			}
			if styleDepth == depth {
				styleDepth = -1
			}
			depth--
			if emit {
				writer.writeEnd(t.Name)
			}

		case xml.CharData:
			if skipDepth >= 0 {
				continue
			}
			if styleDepth >= 0 {
				writer.writeText([]byte(res.scrubCSSText(string(t))))
				continue
			}
			writer.writeText(t)
		}
	}

	if !rootSeen {
		return reject(&res, "document contains no elements")
	}

	res.OK = true
	res.Cleaned = out.Bytes()
	return res
}

func reject(res *Result, reason string) Result {
	res.OK = false
	res.Rejected = true
	res.Reason = reason
	res.Cleaned = nil
	return *res
}

func (r *Result) add(f Finding) {
	r.Findings = append(r.Findings, f)
}

func (r *Result) scrubAttributes(element string, attrs []xml.Attr) []xml.Attr {
	kept := make([]xml.Attr, 0, len(attrs))
	for _, attr := range attrs {
		local := strings.ToLower(attr.Name.Local)
		switch {
		case strings.HasPrefix(local, "on") && len(local) > 2:
			r.add(Finding{Code: "event_handler_removed", Severity: "danger",
				Element: element, Target: local,
				Detail: "event handler attribute dropped"})
			continue
		case local == "style":
			cleaned, changed := r.scrubStyleAttribute(element, attr.Value)
			if changed {
				attr.Value = cleaned
			}
		case urlAttributes[local]:
			if kind, ok := classifyURL(attr.Value); !ok {
				r.add(Finding{Code: "external_reference_removed", Severity: "danger",
					Element: element, Target: local,
					Detail: fmt.Sprintf("%s reference dropped: %q", kind, attr.Value)})
				continue
			}
		}
		kept = append(kept, attr)
	}
	return kept
}

// classifyURL returns (kind, allowed). Only fragments, data URLs and
// same-document relative paths are allowed; any scheme-bearing or
// protocol-relative URL is treated as an external reference.
func classifyURL(raw string) (string, bool) {
	value := strings.TrimSpace(strings.NewReplacer(
		"\t", "", "\n", "", "\r", "", "\f", "", "\x00", "").Replace(raw))
	if value == "" {
		return "", true
	}
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, "#"):
		return "fragment", true
	case strings.HasPrefix(lower, "data:"):
		return "data", true
	case strings.HasPrefix(lower, "//"):
		return "protocol-relative", false
	}
	if u, err := url.Parse(value); err == nil && u.IsAbs() {
		scheme := strings.ToLower(u.Scheme)
		if scheme == "javascript" || scheme == "vbscript" || scheme == "file" {
			return "dangerous-scheme", false
		}
		return "external", false
	}
	return "relative", true
}

func (r *Result) scrubStyleAttribute(element, css string) (string, bool) {
	decls := strings.Split(css, ";")
	kept := make([]string, 0, len(decls))
	changed := false
	for _, decl := range decls {
		if strings.TrimSpace(decl) == "" {
			continue
		}
		if unsafeCSSValue(decl) {
			r.add(Finding{Code: "unsafe_css_removed", Severity: "danger",
				Element: element, Target: "style",
				Detail: "unsafe CSS declaration dropped: " + strings.TrimSpace(decl)})
			changed = true
			continue
		}
		kept = append(kept, decl)
	}
	return strings.Join(kept, "; "), changed
}

func unsafeCSSValue(decl string) bool {
	lower := strings.ToLower(decl)
	switch {
	case strings.Contains(lower, "expression("),
		strings.Contains(lower, "javascript:"),
		strings.Contains(lower, "vbscript:"):
		return true
	}
	for _, match := range urlRE.FindAllString(lower, -1) {
		inner := strings.TrimSpace(match[4 : len(match)-1])
		inner = strings.Trim(inner, `"'`)
		if _, ok := classifyURL(inner); !ok {
			return true
		}
	}
	return false
}
