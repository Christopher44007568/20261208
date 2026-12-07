package term

import "testing"

func testAliases() []Alias {
	return []Alias{
		{ConceptID: "c1", Module: "m1", Language: "en", Surface: "Account", Kind: KindFull,
			TextRefs: []TextRef{{Location: "a.go", Excerpt: "Account"}}},
		{ConceptID: "c1", Module: "m1", Language: "en", Surface: "acct", Kind: KindAbbrev,
			TextRefs: []TextRef{{Location: "b.go", Excerpt: "acct"}}},
		{ConceptID: "c1", Module: "m1", Language: "zh", Surface: "账户", Kind: KindFull},
		{ConceptID: "c2", Module: "m1", Language: "zh", Surface: "账户", Kind: KindFull},
		{ConceptID: "c1", Module: "m2", Language: "en", Surface: "Account", Kind: KindFull},
	}
}

func TestDetectGroupsByConceptModuleLanguage(t *testing.T) {
	d := NewDetector(nil)
	groups, homonyms := d.Detect(testAliases())

	// c1/m1/en conflict; c1/m1/zh single surface (no group); c1/m2/en single.
	if len(groups) != 1 {
		t.Fatalf("expected 1 conflict group, got %d", len(groups))
	}
	g := groups[0]
	if g.ConceptID != "c1" || g.Module != "m1" || g.Language != "en" {
		t.Fatalf("unexpected group key: %+v", g)
	}
	if g.Status != StatusPending {
		t.Fatalf("new group must be pending, got %s", g.Status)
	}
	if got := g.Surfaces(); len(got) != 2 {
		t.Fatalf("expected 2 surfaces, got %v", got)
	}
	if len(g.AffectedTexts()) != 2 {
		t.Fatalf("expected 2 affected texts")
	}

	if len(homonyms) != 1 || len(homonyms[0].Concepts) != 2 {
		t.Fatalf("expected one homonym across c1/c2, got %+v", homonyms)
	}
}

func TestGroupIDStable(t *testing.T) {
	a := GroupID("c", "m", "en")
	b := GroupID("c", "m", "en")
	if a != b {
		t.Fatalf("group ID not stable: %s != %s", a, b)
	}
	if GroupID("c", "m", "zh") == a {
		t.Fatal("different language must produce different group ID")
	}
}

func TestIngestNewSurfaceReopensMergedGroup(t *testing.T) {
	d := NewDetector(nil)
	groups, _ := d.Detect(testAliases())
	groups[0].Status = StatusMerged
	groups[0].Canonical = "Account"

	incoming := []Alias{
		{ConceptID: "c1", Module: "m1", Language: "en", Surface: "ACCT", Kind: KindCase},
	}
	updated := Ingest(groups, incoming)
	g := updated[0]
	if g.Status != StatusPending {
		t.Fatalf("new surface must force pending, got %s", g.Status)
	}
	if g.Canonical != "" {
		t.Fatal("canonical must be cleared on reopen")
	}
	if len(g.Aliases) != 3 {
		t.Fatalf("original aliases must be retained, got %d", len(g.Aliases))
	}
}

func TestIngestSameSurfaceKeepsState(t *testing.T) {
	d := NewDetector(nil)
	groups, _ := d.Detect(testAliases())
	groups[0].Status = StatusMerged
	groups[0].Canonical = "Account"

	updated := Ingest(groups, []Alias{
		{ConceptID: "c1", Module: "m1", Language: "en", Surface: "acct", Kind: KindAbbrev},
	})
	if updated[0].Status != StatusMerged {
		t.Fatal("duplicate surface must not reopen a merged group")
	}
}
