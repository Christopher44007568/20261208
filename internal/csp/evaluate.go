package csp

import (
	"net/url"
	"strings"
)

// Decision values produced by the replay engine.
const (
	DecisionAllowed       = "allowed"       // current policy permits the resource
	DecisionBlocked       = "blocked"       // current policy still blocks it
	DecisionIndeterminate = "indeterminate" // cannot decide from report data
	DecisionError         = "error"         // evaluation itself failed
)

// Input describes one reported violation to re-evaluate.
type Input struct {
	Directive  string // effective-directive, e.g. "script-src"
	PageURI    string // document-uri
	BlockedURI string // blocked-uri; may be "inline", "eval" or a URL
}

// Result is the offline re-evaluation of one event against one policy version.
type Result struct {
	Decision           string   `json:"decision"`
	Allowed            bool     `json:"allowed"`
	GoverningDirective string   `json:"governingDirective"`
	MatchedSource      string   `json:"matchedSource,omitempty"`
	Reason             string   `json:"reason"`
	NormalizedSources  []string `json:"normalizedSources"`
	ResolvedURI        string   `json:"resolvedUri,omitempty"`
}

// Evaluate re-checks a reported violation against p using only local logic.
// It never fetches BlockedURI.
func Evaluate(p *Policy, in Input) Result {
	gov := GoverningDirective(p, in.Directive)
	if gov == "" {
		return Result{
			Decision: DecisionBlocked, Allowed: false,
			GoverningDirective: strings.ToLower(in.Directive),
			Reason:             "当前策略既未定义该指令，也没有 default-src 兜底，资源仍被拦截",
		}
	}
	tokens := p.Directives[gov]
	res := Result{
		GoverningDirective: gov,
		NormalizedSources:  CanonicalTokens(tokens),
	}
	if containsToken(tokens, "'none") {
		res.Decision = DecisionBlocked
		res.Reason = "指令 " + gov + " 包含 'none'，禁止任何来源"
		return res
	}

	switch strings.ToLower(strings.TrimSpace(in.BlockedURI)) {
	case "inline":
		return evalInline(tokens, gov, res)
	case "eval":
		return evalEval(tokens, gov, res)
	}

	resolved := resolveURI(in.PageURI, in.BlockedURI)
	res.ResolvedURI = resolved
	u, err := url.Parse(resolved)
	if err != nil || (u.Scheme == "" && u.Host == "") {
		res.Decision = DecisionBlocked
		res.Reason = "无法将 blocked-uri 解析为可匹配的 URL，且策略来源均不匹配：" + in.BlockedURI
		return res
	}
	if matched, source := matchSourceListForPage(tokens, in.PageURI, resolved); matched {
		res.Decision = DecisionAllowed
		res.Allowed = true
		res.MatchedSource = source
		res.Reason = "当前策略的 " + gov + " 来源 " + source + " 允许该资源"
		return res
	}
	res.Decision = DecisionBlocked
	res.Reason = "当前策略的 " + gov + " 来源列表不包含该资源，重放判定仍为拦截"
	return res
}

func evalInline(tokens []string, gov string, res Result) Result {
	if hasToken(tokens, "'strict-dynamic") {
		res.Decision = DecisionIndeterminate
		res.Reason = "内联资源：策略含 'strict-dynamic'，'unsafe-inline'/主机源被忽略；报告缺少完整内容，无法校验 nonce/hash"
		return res
	}
	if hasToken(tokens, "'unsafe-inline") {
		res.Decision = DecisionAllowed
		res.Allowed = true
		res.MatchedSource = "'unsafe-inline'"
		res.Reason = "当前策略 " + gov + " 包含 'unsafe-inline'，允许内联资源"
		return res
	}
	for _, t := range tokens {
		ct := CanonicalToken(t)
		if strings.HasPrefix(ct, "'nonce-") || strings.HasPrefix(ct, "'sha") {
			res.Decision = DecisionIndeterminate
			res.Reason = "内联资源：策略使用 nonce/hash，而 CSP 报告只含截断样本，无法离线校验完整内容"
			return res
		}
	}
	res.Decision = DecisionBlocked
	res.Reason = "内联资源：" + gov + " 未放行 'unsafe-inline' 或可验证的 nonce/hash"
	return res
}

func evalEval(tokens []string, gov string, res Result) Result {
	if hasToken(tokens, "'unsafe-eval") {
		res.Decision = DecisionAllowed
		res.Allowed = true
		res.MatchedSource = "'unsafe-eval'"
		res.Reason = "当前策略 " + gov + " 包含 'unsafe-eval'，允许 eval 类执行"
		return res
	}
	res.Decision = DecisionBlocked
	res.Reason = "当前策略 " + gov + " 不包含 'unsafe-eval'，eval 仍被拦截"
	return res
}
