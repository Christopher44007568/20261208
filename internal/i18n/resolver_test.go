package i18n

import "testing"

func TestFallbackChain(t *testing.T) {
	got := FallbackChain("zh-CN", "en")
	want := []string{"zh-CN", "zh", "en"}
	if len(got) != len(want) {
		t.Fatalf("chain length = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chain = %v, want %v", got, want)
		}
	}
}

func TestFallbackChainDedupesDefault(t *testing.T) {
	got := FallbackChain("en-US", "en")
	want := []string{"en-US", "en"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("chain = %v, want %v", got, want)
	}
}

func TestExplainRegionalHitStopsEarly(t *testing.T) {
	exp := Explain(SeedCatalog(), DefaultLocale, "zh-CN", "greeting")
	if !exp.Found || exp.ResolvedLocale != "zh-CN" || exp.Value != "你好（简体）" {
		t.Fatalf("unexpected explanation: %+v", exp)
	}
	if len(exp.Chain) != 1 || exp.Chain[0].Status != StatusHit {
		t.Fatalf("chain should stop at first hit: %+v", exp.Chain)
	}
}

func TestExplainEmptyStringIsNeverValidFallback(t *testing.T) {
	// zh-CN defines login.button as "" -> must be skipped, zh value wins.
	exp := Explain(SeedCatalog(), DefaultLocale, "zh-CN", "login.button")
	if !exp.Found || exp.ResolvedLocale != "zh" || exp.Value != "登入" {
		t.Fatalf("empty string must not be selected: %+v", exp)
	}
	if exp.Chain[0].Status != StatusEmpty {
		t.Fatalf("first step must be reported as empty, got %+v", exp.Chain[0])
	}
	if exp.Chain[1].Status != StatusHit {
		t.Fatalf("second step should hit, got %+v", exp.Chain[1])
	}
}

func TestExplainChainsThroughTwoEmptySources(t *testing.T) {
	// logout: missing in zh-CN, empty in zh, non-empty default en.
	exp := Explain(SeedCatalog(), DefaultLocale, "zh-CN", "logout")
	if !exp.Found || exp.ResolvedLocale != "en" || exp.Value != "Sign out" {
		t.Fatalf("expected default fallback: %+v", exp)
	}
	statuses := []SourceStatus{exp.Chain[0].Status, exp.Chain[1].Status, exp.Chain[2].Status}
	want := []SourceStatus{StatusMissing, StatusEmpty, StatusHit}
	for i := range want {
		if statuses[i] != want[i] {
			t.Fatalf("statuses = %v, want %v", statuses, want)
		}
	}
}

func TestExplainAllEmptyMeansMissing(t *testing.T) {
	// legacy.hint is "" in every source: defined everywhere, valid nowhere.
	exp := Explain(SeedCatalog(), DefaultLocale, "zh-CN", "legacy.hint")
	if exp.Found {
		t.Fatalf("all-empty key must be unresolved: %+v", exp)
	}
	for _, step := range exp.Chain {
		if step.Status != StatusEmpty {
			t.Fatalf("every step should be empty: %+v", exp.Chain)
		}
	}
}

func TestExplainAbsentBundleAndMissingKey(t *testing.T) {
	// settings.title only exists in en; requested locale fr-FR has no bundle.
	exp := Explain(SeedCatalog(), DefaultLocale, "fr-FR", "settings.title")
	if !exp.Found || exp.ResolvedLocale != "en" {
		t.Fatalf("expected default hit: %+v", exp)
	}
	if exp.Chain[0].Status != StatusAbsent || exp.Chain[1].Status != StatusAbsent {
		t.Fatalf("fr-FR and fr bundles should be absent: %+v", exp.Chain)
	}
}
