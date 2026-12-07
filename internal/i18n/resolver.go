package i18n

import "strings"

// FallbackChain returns the ordered candidate locales for a requested locale:
// the regional variant first (e.g. zh-CN), then its base language (zh), then
// the default locale. Duplicates are removed while preserving order.
func FallbackChain(requestedLocale, defaultLocale string) []string {
	seen := map[string]bool{}
	chain := make([]string, 0, 3)
	add := func(loc string) {
		loc = strings.TrimSpace(loc)
		if loc == "" || seen[loc] {
			return
		}
		seen[loc] = true
		chain = append(chain, loc)
	}

	add(requestedLocale)
	if idx := strings.IndexAny(requestedLocale, "-_"); idx > 0 {
		add(requestedLocale[:idx])
	}
	add(defaultLocale)
	return chain
}

func stepKind(index int) string {
	switch index {
	case 0:
		return "regional"
	case 1:
		return "base"
	default:
		return "default"
	}
}

// Explain resolves a key for the requested locale and records every fallback
// decision. An empty-string value is reported as StatusEmpty (defined but not
// a valid translation) and the lookup continues to the next candidate.
func Explain(cat Catalog, defaultLocale, requestedLocale, key string) Explanation {
	exp := Explanation{
		Key:             key,
		RequestedLocale: requestedLocale,
		Chain:           []Step{},
	}

	for i, loc := range FallbackChain(requestedLocale, defaultLocale) {
		bundle, ok := cat[loc]
		if !ok {
			exp.Chain = append(exp.Chain, Step{
				Locale: loc,
				Kind:   stepKind(i),
				Status: StatusAbsent,
				Reason: "资源包不存在，跳过该来源",
			})
			continue
		}

		raw, defined := bundle[key]
		switch {
		case !defined:
			exp.Chain = append(exp.Chain, Step{
				Locale: loc,
				Kind:   stepKind(i),
				Status: StatusMissing,
				Reason: "该来源未定义此键，继续回退",
			})
		case raw == "":
			exp.Chain = append(exp.Chain, Step{
				Locale: loc,
				Kind:   stepKind(i),
				Status: StatusEmpty,
				Value:  "",
				Reason: "键已定义但值为空字符串，空串不是有效译文，继续回退",
			})
		default:
			exp.Chain = append(exp.Chain, Step{
				Locale: loc,
				Kind:   stepKind(i),
				Status: StatusHit,
				Value:  raw,
				Reason: "命中非空译文，停止回退",
			})
			exp.Found = true
			exp.ResolvedLocale = loc
			exp.Value = raw
			exp.Reason = "在 " + loc + "（" + stepKind(i) + "）命中有效译文"
			return exp
		}
	}

	exp.Reason = "整条回退链均无有效译文（空字符串不算有效译文），翻译缺失"
	return exp
}

// ExplainAll computes explanations for every key referenced by any locale.
func ExplainAll(cat Catalog, defaultLocale, requestedLocale string) []Explanation {
	keys := AllKeys(cat)
	out := make([]Explanation, 0, len(keys))
	for _, key := range keys {
		out = append(out, Explain(cat, defaultLocale, requestedLocale, key))
	}
	return out
}

// AllKeys returns the sorted union of keys across every bundle.
func AllKeys(cat Catalog) []string {
	seen := map[string]bool{}
	for _, bundle := range cat {
		for key := range bundle {
			seen[key] = true
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sortStrings(keys)
	return keys
}

// AffectedKeys returns the keys whose explanation for requestedLocale can
// change after touching the given locale: the key itself plus, when the
// touched locale is on the fallback chain of requestedLocale, any key that
// previously resolved through (or was blocked by) that locale.
func AffectedKeys(cat Catalog, defaultLocale, requestedLocale, touchedLocale, changedKey string) []string {
	onChain := false
	for _, loc := range FallbackChain(requestedLocale, defaultLocale) {
		if loc == touchedLocale {
			onChain = true
			break
		}
	}

	seen := map[string]bool{changedKey: true}
	if !onChain {
		return keysFromSet(seen)
	}

	// A change anywhere on the active chain can shift resolution for keys
	// that are defined (including as empty strings) in the touched bundle.
	for key := range cat[touchedLocale] {
		seen[key] = true
	}
	return keysFromSet(seen)
}
