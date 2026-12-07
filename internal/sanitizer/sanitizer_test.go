package sanitizer

import (
	"strings"
	"testing"
)

func TestSanitizeStripsScriptsAndEventHandlers(t *testing.T) {
	input := `<p onclick="steal()">hi</p>` +
		`<script>alert(1)</script>` +
		`<img src="x.png" onerror="alert(1)" onload="bad()">` +
		`<iframe src="https://evil.example"></iframe>`
	result := Sanitize(input)

	for _, banned := range []string{"<script", "onclick", "onerror", "onload", "<iframe", "alert", "steal"} {
		if strings.Contains(strings.ToLower(result.HTML), strings.ToLower(banned)) {
			t.Fatalf("banned content survived: %s in %q", banned, result.HTML)
		}
	}
	if !strings.Contains(result.HTML, "<p>hi</p>") {
		t.Fatalf("safe paragraph lost: %q", result.HTML)
	}
	if result.Stats.ElementsDropped < 2 {
		t.Fatalf("expected dropped elements, got %+v", result.Stats)
	}
}

func TestSanitizeKeepsTablesHeadingsAndImages(t *testing.T) {
	input := `<h2>标题</h2>
<table><thead><tr><th>A</th></tr></thead>
<tbody><tr><td colspan="2">单元格</td></tr></tbody></table>
<img src="https://cdn.example/pic.png" alt="图" data-paste-src="https://cdn.example/pic.png">`
	result := Sanitize(input)

	for _, wanted := range []string{"<h2>", "<table>", "<thead>", "<th>", "colspan", "<td", "<img"} {
		if !strings.Contains(result.HTML, wanted) {
			t.Fatalf("missing %s in %q", wanted, result.HTML)
		}
	}
	if result.Stats.Headings != 1 || result.Stats.Tables != 1 || result.Stats.Images != 1 {
		t.Fatalf("stats wrong: %+v", result.Stats)
	}
}

func TestSanitizeURLSchemes(t *testing.T) {
	cases := []struct {
		url      string
		survives bool
		blocked  bool
	}{
		{"https://ok.example/a.png", true, false},
		{"data:image/png;base64,AAAA", true, false},
		{"javascript:alert(1)", false, true},
		{"file:///etc/passwd", false, true},
		{"vbscript:msgbox(1)", false, true},
		{"data:text/html,<script>alert(1)</script>", false, true},
	}
	for _, tc := range cases {
		result := Sanitize(`<img src="` + tc.url + `">`)
		hasImg := strings.Contains(result.HTML, "src=")
		if hasImg != tc.survives {
			t.Fatalf("url %q survival = %v, want %v (html=%q)", tc.url, hasImg, tc.survives, result.HTML)
		}
		if result.Stats.ImagesBlocked > 0 != tc.blocked {
			t.Fatalf("url %q blocked flag wrong: %+v", tc.url, result.Stats)
		}
	}
}

func TestSanitizeDropsCommentsAndUnknownTags(t *testing.T) {
	input := `<!--[if gte mso 9]><xml>office conditional</xml><![endif]-->` +
		`<o:p>office text</o:p><w:custom>word text</w:custom><p>plain</p>`
	result := Sanitize(input)

	if strings.Contains(result.HTML, "<!--") || strings.Contains(result.HTML, "<o:p") ||
		strings.Contains(result.HTML, "<w:custom") || strings.Contains(result.HTML, "<xml") {
		t.Fatalf("office noise survived: %q", result.HTML)
	}
	if !strings.Contains(result.HTML, "office text") || !strings.Contains(result.HTML, "word text") {
		t.Fatalf("text inside unknown tags should be unwrapped: %q", result.HTML)
	}
	if result.Stats.CommentsRemoved < 1 {
		t.Fatalf("comment not counted: %+v", result.Stats)
	}
}

func TestSanitizeLinkSafety(t *testing.T) {
	result := Sanitize(`<a href="https://example.com" target="_blank">x</a>`)
	if !strings.Contains(result.HTML, "rel=\"noopener noreferrer\"") {
		t.Fatalf("target blank link needs noopener rel: %q", result.HTML)
	}

	blocked := Sanitize(`<a href="javascript:alert(1)">x</a>`)
	if strings.Contains(blocked.HTML, "href") {
		t.Fatalf("javascript href survived: %q", blocked.HTML)
	}
}
