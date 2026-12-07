package i18n

import "testing"

func TestIncrementalRecomputeOnlyTouchesAffectedKeys(t *testing.T) {
	store := NewStore(DefaultLocale, SeedCatalog())
	cat := store.Current().Catalog
	cache := NewExplainCache(DefaultLocale, "zh-CN")
	cache.FullRefresh(cat)

	before := cache.Stats()
	if before.FullRefreshes != 1 || before.Total == 0 {
		t.Fatalf("unexpected initial stats: %+v", before)
	}

	login := "登入"
	res := store.Patch(PatchOp{Locale: "zh-CN", Key: "login.button", Value: &login}, "zh-CN")

	// Only keys whose lookup can change may be recomputed.
	cache.Recompute(store.Current().Catalog, res.AffectedKeys)
	after := cache.Stats()
	if after.FullRefreshes != 1 {
		t.Fatalf("incremental edit must not trigger a full refresh: %+v", after)
	}
	if after.IncrementalRuns != 1 || after.Recomputed != len(res.AffectedKeys) {
		t.Fatalf("only affected keys should be recomputed: %+v", after)
	}

	exp, ok := cache.Get("login.button")
	if !ok || !exp.Found || exp.ResolvedLocale != "zh-CN" {
		t.Fatalf("patched key should now resolve at zh-CN: %+v", exp)
	}
}

func TestDeleteSourceObjectDoesNotFullRefreshAndRestoresCandidates(t *testing.T) {
	store := NewStore(DefaultLocale, SeedCatalog())
	cache := NewExplainCache(DefaultLocale, "zh-CN")
	cache.FullRefresh(store.Current().Catalog)

	// zh-CN greeting masks the zh / en candidates. Delete it.
	res := store.Patch(PatchOp{Locale: "zh-CN", Key: "greeting", Value: nil}, "zh-CN")
	if !res.Deleted {
		t.Fatalf("deletion should be reported")
	}
	cache.Recompute(store.Current().Catalog, res.AffectedKeys)

	stats := cache.Stats()
	if stats.FullRefreshes != 1 {
		t.Fatalf("deleting a source object must not refresh full results: %+v", stats)
	}
	exp, ok := cache.Get("greeting")
	if !ok || exp.ResolvedLocale != "zh" || exp.Value != "你好" {
		t.Fatalf("original candidate list should be restored: %+v", exp)
	}
	if exp.Chain[0].Status != StatusMissing {
		t.Fatalf("first step must now show missing: %+v", exp.Chain[0])
	}
}

func TestVersionBumpsAndDiff(t *testing.T) {
	store := NewStore(DefaultLocale, SeedCatalog())
	v1 := store.Version()

	val := "再见"
	store.Patch(PatchOp{Locale: "zh", Key: "greeting", Value: &val}, "zh-CN")
	if store.Version() != v1+1 {
		t.Fatalf("version should bump on each mutation")
	}

	diff, ok := store.Diff(v1, store.Version())
	if !ok || len(diff.Changes) != 1 {
		t.Fatalf("expected one change, got %+v (ok=%v)", diff, ok)
	}
	ch := diff.Changes[0]
	if ch.Locale != "zh" || ch.Key != "greeting" || *ch.NewValue != "再见" {
		t.Fatalf("unexpected change: %+v", ch)
	}
}

func TestEmptyStringPatchStaysDefinedButInvalid(t *testing.T) {
	store := NewStore(DefaultLocale, SeedCatalog())
	empty := ""
	store.Patch(PatchOp{Locale: "zh", Key: "login.button", Value: &empty}, "zh-CN")

	exp := Explain(store.Current().Catalog, DefaultLocale, "zh-CN", "login.button")
	// zh-CN is "" and zh now also "": both reported empty, en still wins.
	if !exp.Found || exp.ResolvedLocale != "en" {
		t.Fatalf("default en should still resolve: %+v", exp)
	}
	if exp.Chain[0].Status != StatusEmpty || exp.Chain[1].Status != StatusEmpty {
		t.Fatalf("both regional and base should report empty: %+v", exp.Chain)
	}
}
