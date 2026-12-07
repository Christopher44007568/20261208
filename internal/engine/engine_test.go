package engine

import (
	"strings"
	"testing"
)

func TestRenderVariablesAndEscaping(t *testing.T) {
	src := "<h1>{{ title }}</h1><p>{{ user.name }}</p>"
	data := map[string]any{
		"title": "Hi",
		"user":  map[string]any{"name": "<b>ann</b>"},
	}
	out, err := Render(src, data, RenderOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "<h1>Hi</h1>") {
		t.Fatalf("missing variable output: %q", out)
	}
	if strings.Contains(out, "<b>ann</b>") || !strings.Contains(out, "&lt;b&gt;ann&lt;/b&gt;") {
		t.Fatalf("interpolation was not escaped: %q", out)
	}
}

func TestRenderConditions(t *testing.T) {
	src := `{{if age >= 18}}adult{{elseif age >= 13}}teen{{else}}child{{endif}}`
	cases := map[float64]string{20: "adult", 15: "teen", 5: "child"}
	for age, want := range cases {
		out, err := Render(src, map[string]any{"age": age}, RenderOptions{})
		if err != nil {
			t.Fatalf("age %v: %v", age, err)
		}
		if out != want {
			t.Fatalf("age %v: got %q want %q", age, out, want)
		}
	}
}

func TestRenderLoops(t *testing.T) {
	src := `<ul>{{each item in items}}<li>{{ item }}</li>{{endeach}}</ul>`
	data := map[string]any{"items": []any{"a", "b", "c"}}
	out, err := Render(src, data, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := "<ul><li>a</li><li>b</li><li>c</li></ul>"
	if out != want {
		t.Fatalf("got %q want %q", out, want)
	}
}

func TestSyntaxErrorLocated(t *testing.T) {
	src := "line one\n{{ if age > }}\n{{ endif }}"
	_, err := Render(src, nil, RenderOptions{})
	re, ok := err.(*Error)
	if !ok {
		t.Fatalf("expected *Error, got %T: %v", err, err)
	}
	if re.Line != 2 {
		t.Fatalf("expected line 2, got %d (%v)", re.Line, err)
	}
	if re.Kind != "syntax" || !strings.Contains(re.Expr, "age >") {
		t.Fatalf("unexpected diagnostic: %+v", re)
	}
}

func TestRuntimeErrorLocatedToExpression(t *testing.T) {
	src := "{{ ok }}\n{{ missing }}"
	_, err := Render(src, map[string]any{"ok": "x"}, RenderOptions{})
	re, ok := err.(*Error)
	if !ok {
		t.Fatalf("expected *Error, got %T", err)
	}
	if re.Line != 2 || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("error not located to line 2 expression: %v", err)
	}
}

func TestLoopBudgetStopsAndKeepsPartial(t *testing.T) {
	src := "{{each n in nums}}[{{ n }}]{{endeach}}"
	data := map[string]any{"nums": []any{1, 2, 3, 4, 5}}
	out, err := Render(src, data, RenderOptions{LoopBudget: 3})
	if err == nil {
		t.Fatal("expected loop budget error")
	}
	if _, ok := err.(*LoopBudgetError); !ok {
		t.Fatalf("expected *LoopBudgetError, got %T: %v", err, err)
	}
	if out != "[1][2][3]" {
		t.Fatalf("partial output not preserved: %q", out)
	}
}

func TestSanitizeRemovesExecutableContent(t *testing.T) {
	input := `<p onclick="steal()">a</p>` +
		`<script>alert(1)</script>` +
		`<a href="javascript:alert(1)">x</a>` +
		`<img src="x" onerror="alert(1)">` +
		`<iframe src="y"></iframe>`
	out := Sanitize(input)
	lower := strings.ToLower(out)
	for _, banned := range []string{"<script", "onclick", "onerror", "javascript:", "<iframe"} {
		if strings.Contains(lower, banned) {
			t.Fatalf("sanitized output still contains %q: %q", banned, out)
		}
	}
	if !strings.Contains(out, "<p>a</p>") || !strings.Contains(out, "<img") {
		t.Fatalf("safe content was removed: %q", out)
	}
}

func TestUnclosedTagDiagnostic(t *testing.T) {
	_, err := Render("hello {{ name", nil, RenderOptions{})
	if err == nil || !strings.Contains(err.Error(), "unclosed tag") {
		t.Fatalf("expected unclosed tag error, got %v", err)
	}
}

func TestMissingEndeach(t *testing.T) {
	src := "{{each x in xs}}{{ x }}"
	_, err := Render(src, map[string]any{"xs": []any{1}}, RenderOptions{})
	if err == nil || !strings.Contains(err.Error(), "endeach") {
		t.Fatalf("expected missing endeach error, got %v", err)
	}
}
