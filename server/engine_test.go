package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestEngine(t *testing.T) (*Engine, func()) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join("..", "data", ".pristine")
	for _, sub := range []string{"locales", "templates"} {
		if err := copyDir(filepath.Join(src, sub), filepath.Join(root, sub)); err != nil {
			t.Fatalf("copy fixtures: %v", err)
		}
	}
	engine := NewEngine(NewStore(root))
	return engine, func() {}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func TestPreviewListsLocalesAndReferences(t *testing.T) {
	engine, _ := newTestEngine(t)
	resp, err := engine.Preview(RenameRequest{
		Object: "checkout",
		Pairs:  []RenamePair{{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Pairs) != 1 || resp.Pairs[0].Status != "ok" {
		t.Fatalf("unexpected pairs: %+v", resp.Pairs)
	}
	if got := len(resp.Pairs[0].Locales); got != 3 {
		t.Fatalf("expected 3 locale hits, got %d", got)
	}
	if got := len(resp.Pairs[0].References); got != 2 {
		t.Fatalf("expected 2 template references, got %d", got)
	}
}

func TestPreviewConflictDuplicateMissing(t *testing.T) {
	engine, _ := newTestEngine(t)
	resp, err := engine.Preview(RenameRequest{
		Object: "checkout",
		Pairs: []RenamePair{
			{OldKey: "checkout.cancel", NewKey: "cart.title"},        // conflict
			{OldKey: "checkout.submit", NewKey: "checkout.confirm"},  // conflict too
			{OldKey: "checkout.ghost", NewKey: "checkout.phantom"},   // missing
			{OldKey: "checkout.confirm", NewKey: "checkout.confirm"}, // duplicate (same key)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Conflicts) != 2 {
		t.Fatalf("expected 2 conflicts, got %v", resp.Conflicts)
	}
	if len(resp.Duplicates) != 1 {
		t.Fatalf("expected 1 duplicate, got %v", resp.Duplicates)
	}
	if len(resp.Missing) != 1 {
		t.Fatalf("expected 1 missing, got %v", resp.Missing)
	}
}

func TestSynonymAdditionIsNotRename(t *testing.T) {
	engine, _ := newTestEngine(t)
	resp, err := engine.Preview(RenameRequest{
		Object: "checkout",
		Pairs:  []RenamePair{{OldKey: "checkout.nonexistent", NewKey: "cart.title"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := resp.Pairs[0]
	if p.Status != "missing" {
		t.Fatalf("synonym addition must not be treated as rename, got %s", p.Status)
	}
	if !strings.Contains(p.Detail, "同义键") {
		t.Fatalf("expected synonym note, got %q", p.Detail)
	}
}

func TestApplyRequiresConflictConfirmation(t *testing.T) {
	engine, _ := newTestEngine(t)
	req := RenameRequest{
		Object: "checkout",
		Pairs:  []RenamePair{{OldKey: "checkout.cancel", NewKey: "cart.title"}},
	}
	resp, _, err := engine.Apply(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Applied {
		t.Fatal("apply without conflict confirmation must abort")
	}
	resp, _, err = engine.Apply(req, []string{"checkout.cancel"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Applied {
		t.Fatalf("apply with confirmation should succeed: %s", resp.Message)
	}
}

func TestApplyUpdatesLocalesAndTemplates(t *testing.T) {
	engine, _ := newTestEngine(t)
	req := RenameRequest{
		Object: "checkout",
		Pairs:  []RenamePair{{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"}},
	}
	resp, _, err := engine.Apply(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Applied || len(resp.Updated) != 5 {
		t.Fatalf("expected 5 updated files, got %+v", resp)
	}
	en := readFile(t, filepath.Join(engine.Store.LocalesDir, "en.json"))
	if strings.Contains(en, "checkout.submit") || !strings.Contains(en, "checkout.placeOrder") {
		t.Fatalf("en.json not renamed:\n%s", en)
	}
	tmpl := readFile(t, filepath.Join(engine.Store.TemplatesDir, "checkout.html"))
	if strings.Contains(tmpl, "checkout.submit") || !strings.Contains(tmpl, "checkout.placeOrder") {
		t.Fatalf("template not renamed:\n%s", tmpl)
	}
}

func TestPartialFailureRollsBackEverything(t *testing.T) {
	engine, _ := newTestEngine(t)
	req := RenameRequest{
		Object: "checkout",
		Pairs:  []RenamePair{{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"}},
	}
	failAfterFiles = 1
	defer func() { failAfterFiles = -1 }()
	resp, _, err := engine.Apply(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Applied || !resp.RolledBack {
		t.Fatalf("expected rollback, got %+v", resp)
	}
	for _, name := range []string{"en.json", "zh-CN.json", "ja.json"} {
		content := readFile(t, filepath.Join(engine.Store.LocalesDir, name))
		if strings.Contains(content, "checkout.placeOrder") {
			t.Fatalf("%s left with new key after rollback", name)
		}
		if !strings.Contains(content, "checkout.submit") {
			t.Fatalf("%s lost old key after rollback", name)
		}
	}
	tmpl := readFile(t, filepath.Join(engine.Store.TemplatesDir, "checkout.html"))
	if strings.Contains(tmpl, "checkout.placeOrder") {
		t.Fatal("template left with new key after rollback")
	}
}

func TestUndoRestoresOriginalKeysAndReferences(t *testing.T) {
	engine, _ := newTestEngine(t)
	req := RenameRequest{
		Object: "checkout",
		Pairs:  []RenamePair{{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"}},
	}
	resp, snap, err := engine.Apply(req, nil)
	if err != nil || !resp.Applied {
		t.Fatalf("apply failed: %+v %v", resp, err)
	}
	restored := engine.restore(snap)
	if len(restored) != 5 {
		t.Fatalf("expected 5 restored files, got %d", len(restored))
	}
	en := readFile(t, filepath.Join(engine.Store.LocalesDir, "en.json"))
	if !strings.Contains(en, "checkout.submit") || strings.Contains(en, "checkout.placeOrder") {
		t.Fatalf("undo did not restore en.json:\n%s", en)
	}
	tmpl := readFile(t, filepath.Join(engine.Store.TemplatesDir, "summary.html"))
	if !strings.Contains(tmpl, `t("checkout.submit")`) {
		t.Fatalf("undo did not restore template reference:\n%s", tmpl)
	}
}

func TestSavedResultsPerObjectAndFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.json")
	rs := NewResultStore(path)
	rs.Add("checkout", "submit", SavedResult{Action: "apply", Applied: true, Message: "ok"})
	rs.Add("checkout", "cancel", SavedResult{Action: "apply", Applied: true, Message: "other"})
	rs.Add("cart", "", SavedResult{Action: "undo", Applied: true})

	if got := rs.List("checkout", "submit"); len(got) != 1 || got[0].Message != "ok" {
		t.Fatalf("wrong results for checkout/submit: %+v", got)
	}
	if got := rs.List("checkout", "cancel"); len(got) != 1 {
		t.Fatalf("wrong results for checkout/cancel: %+v", got)
	}
	if got := rs.List("checkout", ""); len(got) != 0 {
		t.Fatalf("filter must isolate results: %+v", got)
	}

	reloaded := NewResultStore(path)
	if got := reloaded.List("checkout", "submit"); len(got) != 1 {
		t.Fatalf("results not persisted: %+v", got)
	}
}
