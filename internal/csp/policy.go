// Package csp implements a small, offline Content-Security-Policy parser and
// evaluator used by the violation replayer. It never performs network I/O.
package csp

import (
	"fmt"
	"regexp"
	"strings"
)

// knownDirectives is the set of CSP directive names this replayer understands
// (CSP level 1–3 plus common reporting/sandbox directives).
var knownDirectives = map[string]bool{
	"default-src": true, "script-src": true, "style-src": true, "img-src": true,
	"font-src": true, "connect-src": true, "media-src": true, "object-src": true,
	"frame-src": true, "child-src": true, "worker-src": true, "manifest-src": true,
	"prefetch-src": true, "navigate-to": true, "base-uri": true, "form-action": true,
	"frame-ancestors": true, "report-uri": true, "report-to": true, "sandbox": true,
	"upgrade-insecure-requests": true, "block-all-mixed-content": true,
	"require-trusted-types-for": true, "trusted-types": true,
	"script-src-elem": true, "script-src-attr": true, "style-src-elem": true,
	"style-src-attr": true,
}

var directiveNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// booleanDirectives may appear without source expressions.
var booleanDirectives = map[string]bool{
	"upgrade-insecure-requests": true, "block-all-mixed-content": true,
}

// Policy is a parsed CSP header value.
type Policy struct {
	Raw        string              `json:"raw"`
	Directives map[string][]string `json:"directives"`
	Order      []string            `json:"order"`
}

// Parse parses a CSP policy string ("directive source ...; directive ...").
// It returns an error when the text contains no usable directive clause.
func Parse(raw string) (*Policy, error) {
	p := &Policy{Raw: strings.TrimSpace(raw), Directives: map[string][]string{}}
	if p.Raw == "" {
		return nil, fmt.Errorf("策略内容为空")
	}
	for _, clause := range strings.Split(p.Raw, ";") {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		fields := strings.Fields(clause)
		name := strings.ToLower(fields[0])
		if !directiveNameRE.MatchString(name) || !knownDirectives[name] {
			return nil, fmt.Errorf("无法识别的 CSP 指令 %q：请使用如 script-src、default-src、style-src 的标准指令", fields[0])
		}
		sources := fields[1:]
		if len(sources) == 0 && !booleanDirectives[name] && name != "sandbox" &&
			name != "report-uri" && name != "report-to" && name != "frame-ancestors" &&
			name != "require-trusted-types-for" && name != "trusted-types" &&
			name != "navigate-to" && name != "base-uri" && name != "form-action" {
			return nil, fmt.Errorf("指令 %s 缺少来源表达式（例如 'self' 或 https://example.com）", name)
		}
		if _, exists := p.Directives[name]; !exists {
			p.Order = append(p.Order, name)
		}
		p.Directives[name] = append(p.Directives[name], sources...)
	}
	if len(p.Order) == 0 {
		return nil, fmt.Errorf("未解析到任何 CSP 指令（应为如 script-src 'self' 的形式）")
	}
	return p, nil
}

// CanonicalToken normalizes a source expression for set comparison. The
// payloads of nonce/hash expressions stay case-sensitive.
func CanonicalToken(tok string) string {
	t := strings.TrimSpace(tok)
	lower := strings.ToLower(t)
	switch {
	case lower == "'self'", lower == "'none'", lower == "'unsafe-inline'",
		lower == "'unsafe-eval'", lower == "'unsafe-hashes'",
		lower == "'strict-dynamic'", lower == "'report-sample'",
		lower == "'unsafe-allow-redirects'":
		return lower
	case strings.HasPrefix(lower, "'nonce-"):
		// 'nonce-<value>' — only the keyword is case-insensitive.
		return "'nonce-" + t[len("'nonce-"):]
	case strings.HasPrefix(lower, "'sha256-"), strings.HasPrefix(lower, "'sha384-"),
		strings.HasPrefix(lower, "'sha512-"):
		// Hash base64 is case-sensitive but the algorithm prefix is not.
		idx := strings.Index(t, "-")
		return strings.ToLower(t[:idx+1]) + t[idx+1:]
	default:
		return strings.ToLower(t)
	}
}

// CanonicalSet returns the sorted? no — it returns the canonical tokens in
// order; callers compare as sets via SameSources.
func CanonicalTokens(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, CanonicalToken(t))
	}
	return out
}

// SameSources reports whether two source lists express the same allow set,
// ignoring order and duplicate tokens.
func SameSources(a, b []string) bool {
	sa := map[string]struct{}{}
	for _, t := range CanonicalTokens(a) {
		sa[t] = struct{}{}
	}
	sb := map[string]struct{}{}
	for _, t := range CanonicalTokens(b) {
		sb[t] = struct{}{}
	}
	if len(sa) != len(sb) {
		return false
	}
	for k := range sa {
		if _, ok := sb[k]; !ok {
			return false
		}
	}
	return true
}

// FallbackChain returns the directive lookup chain for a violation directive.
// CSP3 lets worker-src/frame-src fall back through child-src to default-src.
func FallbackChain(directive string) []string {
	d := strings.ToLower(strings.TrimSpace(directive))
	switch d {
	case "worker-src":
		return []string{"worker-src", "child-src", "default-src"}
	case "frame-src":
		return []string{"frame-src", "child-src", "default-src"}
	case "child-src":
		return []string{"child-src", "default-src"}
	default:
		return []string{d, "default-src"}
	}
}

// GoverningDirective returns the first directive in the fallback chain that
// the policy actually defines, or "" when the policy defines none of them.
func GoverningDirective(p *Policy, directive string) string {
	for _, d := range FallbackChain(directive) {
		if _, ok := p.Directives[d]; ok {
			return d
		}
	}
	return ""
}
