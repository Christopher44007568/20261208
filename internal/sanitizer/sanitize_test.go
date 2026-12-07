package sanitizer

import (
	"strings"
	"testing"
)

func hasCode(findings []Finding, code string) bool {
	for _, f := range findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func TestSanitizeForeignObjectScrubbed(t *testing.T) {
	input := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">
  <foreignObject width="100" height="50">
    <body xmlns="http://www.w3.org/1999/xhtml">
      <p onclick="steal()" style="background:url(https://evil.test/x.png)">hi</p>
      <script>alert(1)</script>
      <a href="https://evil.test">x</a>
    </body>
  </foreignObject>
</svg>`)

	res := Sanitize(input)
	if !res.OK || res.Rejected {
		t.Fatalf("expected ok, got rejected: %s", res.Reason)
	}
	if !res.HasForeignObject {
		t.Error("expected HasForeignObject true")
	}
	for _, code := range []string{
		"foreignobject_scrubbed", "event_handler_removed",
		"script_removed", "external_reference_removed", "unsafe_css_removed",
	} {
		if !hasCode(res.Findings, code) {
			t.Errorf("missing finding %q", code)
		}
	}
	out := string(res.Cleaned)
	for _, bad := range []string{"onclick", "steal()", "alert(1)", "https://evil.test", "<script"} {
		if strings.Contains(out, bad) {
			t.Errorf("cleaned output still contains %q: %s", bad, out)
		}
	}
	if !strings.Contains(out, "foreignObject") || !strings.Contains(out, "<p") {
		t.Errorf("foreignObject structure should be preserved: %s", out)
	}
	if !strings.Contains(out, `viewBox="0 0 100 100"`) {
		t.Error("viewBox must be preserved for zoom/pan integrity")
	}
}

func TestSanitizeExternalReferencesAndStyle(t *testing.T) {
	input := []byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="40" height="40">
  <style>@import url(https://cdn.test/a.css); .b{background:url(//cdn.test/b.png);width:10px}</style>
  <image xlink:href="https://cdn.test/logo.png"/>
  <use href="#shape"/>
  <a xlink:href="javascript:alert(1)"><rect width="2" height="2"/></a>
  <rect fill="url(#grad)"/>
</svg>`)
	res := Sanitize(input)
	if !res.OK {
		t.Fatalf("unexpected rejection: %s", res.Reason)
	}
	for _, code := range []string{
		"external_css_removed", "unsafe_css_removed",
		"external_reference_removed",
	} {
		if !hasCode(res.Findings, code) {
			t.Errorf("missing finding %q", code)
		}
	}
	out := string(res.Cleaned)
	for _, bad := range []string{"cdn.test", "@import", "javascript:alert"} {
		if strings.Contains(out, bad) {
			t.Errorf("cleaned output contains %q: %s", bad, out)
		}
	}
	if !strings.Contains(out, `href="#shape"`) || !strings.Contains(out, `fill="url(#grad)"`) {
		t.Error("fragment and data-like references must be retained: " + out)
	}
}

func TestSanitizeRejections(t *testing.T) {
	cases := map[string][]byte{
		"malformed":      []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect></svg>`),
		"wrong root":     []byte(`<html xmlns="http://www.w3.org/1999/xhtml"></html>`),
		"empty":          []byte(``),
		"doctype entity": []byte(`<!DOCTYPE svg [<!ENTITY x "y">]><svg xmlns="http://www.w3.org/2000/svg">&x;</svg>`),
	}
	for name, input := range cases {
		res := Sanitize(input)
		if res.OK || !res.Rejected || res.Reason == "" || len(res.Cleaned) != 0 {
			t.Errorf("%s: expected rejection with reason and no cleaned bytes, got %+v", name, res)
		}
	}
}

func TestSanitizeProcInstAndComments(t *testing.T) {
	input := []byte(`<?xml-stylesheet href="https://evil.test/s.css"?>
<!-- note -->
<svg xmlns="http://www.w3.org/2000/svg"><circle r="3"/></svg>`)
	res := Sanitize(input)
	if !res.OK {
		t.Fatalf("unexpected rejection: %s", res.Reason)
	}
	if !hasCode(res.Findings, "external_stylesheet") || !hasCode(res.Findings, "comment_removed") {
		t.Errorf("missing expected findings: %+v", res.Findings)
	}
	if strings.Contains(string(res.Cleaned), "xml-stylesheet") {
		t.Error("processing instruction must be removed")
	}
}

func TestClassifyURL(t *testing.T) {
	allowed := []string{"#id", "data:image/png;base64,AAAA", "img/a.svg", "", "/local/a"}
	for _, u := range allowed {
		if _, ok := classifyURL(u); !ok {
			t.Errorf("expected allowed: %q", u)
		}
	}
	blocked := []string{
		"https://x.test/a", "http://x.test", "//x.test/a",
		"javascript:alert(1)", "  JaVaScRiPt:alert(1)", "file:///etc/passwd",
	}
	for _, u := range blocked {
		if _, ok := classifyURL(u); ok {
			t.Errorf("expected blocked: %q", u)
		}
	}
}
