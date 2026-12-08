package csp

import "testing"

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := Parse("?? not a policy !!"); err == nil {
		t.Fatal("expected parse error for garbage directive name")
	}
	if _, err := Parse(""); err == nil {
		t.Fatal("expected error for empty policy")
	}
	if _, err := Parse("script-src"); err == nil {
		t.Fatal("expected error for source directive without sources")
	}
	p, err := Parse("default-src 'self'; script-src 'self' https://example.com;")
	if err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
	if len(p.Order) != 2 || p.Directives["script-src"][1] != "https://example.com" {
		t.Fatalf("unexpected parse result: %+v", p.Directives)
	}
}

func TestEvaluateURLSources(t *testing.T) {
	cases := []struct {
		name                             string
		policy, directive, page, blocked string
		want                             string
		src                              string
	}{
		{"self same origin", "script-src 'self'", "script-src", "https://app.example.com/page", "https://app.example.com/a.js", DecisionAllowed, "'self'"},
		{"self rejects subdomain", "script-src 'self'", "script-src", "https://app.example.com/page", "https://sub.app.example.com/a.js", DecisionBlocked, ""},
		{"exact host", "script-src 'self' https://cdn.example.net", "script-src", "https://app.example.com", "https://cdn.example.net/x.js", DecisionAllowed, "https://cdn.example.net"},
		{"wildcard host matches port", "script-src https://*.example.org:8443", "script-src", "https://app.example.com", "https://api.example.org:8443/x", DecisionAllowed, "https://*.example.org:8443"},
		{"wildcard host port mismatch", "script-src https://*.example.org:8443", "script-src", "https://app.example.com", "https://api.example.org:9999/x", DecisionBlocked, ""},
		{"wildcard host default port", "script-src https://*.example.org", "script-src", "https://app.example.com", "https://api.example.org/x", DecisionAllowed, "https://*.example.org"},
		{"scheme source", "script-src https:", "script-src", "https://app.example.com", "https://anything.test/a.js", DecisionAllowed, "https:"},
		{"data scheme for img", "img-src data:", "img-src", "https://app.example.com", "data:image/png;base64,AAAA", DecisionAllowed, "data:"},
		{"none blocks", "frame-src 'none'", "frame-src", "https://app.example.com", "https://embed.test/f", DecisionBlocked, ""},
		{"default-src fallback none", "default-src 'none'", "connect-src", "https://app.example.com", "https://app.example.com/api", DecisionBlocked, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pol := mustParse(t, tc.policy)
			got := Evaluate(pol, Input{Directive: tc.directive, PageURI: tc.page, BlockedURI: tc.blocked})
			if got.Decision != tc.want {
				t.Fatalf("decision=%s reason=%s want %s", got.Decision, got.Reason, tc.want)
			}
			if tc.src != "" && got.MatchedSource != tc.src {
				t.Fatalf("matched=%q want %q", got.MatchedSource, tc.src)
			}
		})
	}
}

func TestEvaluateInlineAndEval(t *testing.T) {
	unsafe := mustParse(t, "script-src 'self' 'unsafe-inline' 'unsafe-eval'")
	if got := Evaluate(unsafe, Input{Directive: "script-src", PageURI: "https://a.test", BlockedURI: "inline"}); got.Decision != DecisionAllowed {
		t.Fatalf("inline with unsafe-inline: %s %s", got.Decision, got.Reason)
	}
	if got := Evaluate(unsafe, Input{Directive: "script-src", PageURI: "https://a.test", BlockedURI: "eval"}); got.Decision != DecisionAllowed {
		t.Fatalf("eval with unsafe-eval: %s", got.Decision)
	}
	strict := mustParse(t, "script-src 'self'")
	if got := Evaluate(strict, Input{Directive: "script-src", PageURI: "https://a.test", BlockedURI: "inline"}); got.Decision != DecisionBlocked {
		t.Fatalf("inline strict: got %s", got.Decision)
	}
	nonce := mustParse(t, "script-src 'nonce-abc123'")
	if got := Evaluate(nonce, Input{Directive: "script-src", PageURI: "https://a.test", BlockedURI: "inline"}); got.Decision != DecisionIndeterminate {
		t.Fatalf("nonce inline should be indeterminate without content, got %s", got.Decision)
	}
}

func TestRelativeBlockedURIResolves(t *testing.T) {
	pol := mustParse(t, "script-src 'self'")
	got := Evaluate(pol, Input{Directive: "script-src", PageURI: "https://shop.example.com/cart", BlockedURI: "/assets/app.js"})
	if got.Decision != DecisionAllowed || got.ResolvedURI != "https://shop.example.com/assets/app.js" {
		t.Fatalf("relative resolution wrong: %+v", got)
	}
}

func TestDiffAndAffectedKeys(t *testing.T) {
	v1 := mustParse(t, "default-src 'self'; script-src 'self' https://a.example; style-src 'self'")
	v2 := mustParse(t, "default-src 'self'; script-src 'self' https://a.example https://b.example; style-src 'self' 'unsafe-inline'")
	changes := Diff(v1, v2)
	names := ChangedDirectiveNames(changes)
	if len(names) != 2 || names[0] != "script-src" || names[1] != "style-src" {
		t.Fatalf("changes=%v", names)
	}
	if SameSources([]string{"'self'", "https://a.example"}, []string{"https://a.example", "'Self'"}) == false {
		t.Fatal("canonical set comparison should ignore order and keyword case")
	}
	// worker-src falls back through child-src to default-src.
	chain := FallbackChain("worker-src")
	if chain[0] != "worker-src" || chain[len(chain)-1] != "default-src" {
		t.Fatalf("fallback chain wrong: %v", chain)
	}
	p := mustParse(t, "default-src 'self'")
	if gov := GoverningDirective(p, "worker-src"); gov != "default-src" {
		t.Fatalf("worker-src should govern via default-src, got %q", gov)
	}
}

func mustParse(t *testing.T, text string) *Policy {
	t.Helper()
	p, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return p
}
