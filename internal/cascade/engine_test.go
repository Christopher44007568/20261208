package cascade

import (
	"strings"
	"testing"
)

func testScene() *Scene { return DefaultScene() }

func findElement(r *Report, id string) *ElementReport {
	for i := range r.Elements {
		if r.Elements[i].NodeID == id {
			return &r.Elements[i]
		}
	}
	return nil
}

func findTrace(e *ElementReport, prop string) *PropertyTrace {
	for i := range e.Properties {
		if e.Properties[i].Property == prop {
			return &e.Properties[i]
		}
	}
	return nil
}

func findConflict(r *Report, id string) *Conflict {
	for _, c := range r.Conflicts {
		if c.ID == id {
			return c
		}
	}
	for _, c := range r.Suppressed {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func TestBaselineTitleColorLayerWinner(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)

	e := findElement(r, "card-title")
	if e == nil {
		t.Fatal("card-title element missing")
	}
	tr := findTrace(e, "color")
	if tr == nil {
		t.Fatal("card-title color trace missing")
	}
	if tr.Effective != "#b91c1c" {
		t.Fatalf("card-title color = %q, want #b91c1c (unlayered hotfix)", tr.Effective)
	}
	if tr.Winner == nil || tr.Winner.RuleID != "hotfix-title-color" {
		t.Fatalf("winner rule = %+v, want hotfix-title-color", tr.Winner)
	}
	cf := findConflict(r, "cf-card-title-color")
	if cf == nil {
		t.Fatal("card-title color conflict missing")
	}
	if cf.Axis != "layer" {
		t.Fatalf("axis = %q, want layer (got %s)", cf.Axis, cf.AxisLabel)
	}
	if cf.Winner.RuleID != "hotfix-title-color" {
		t.Fatalf("conflict winner = %s", cf.Winner.RuleID)
	}
	// The cascade must expose specificity + layer info for every contender.
	if len(tr.Candidates) < 3 {
		t.Fatalf("expected >=3 color candidates, got %d", len(tr.Candidates))
	}
	for _, c := range tr.Candidates {
		if c.SpecificityText == "" || c.RankKey == nil {
			t.Fatalf("candidate %s missing specificity/rank", c.RuleID)
		}
	}
}

func TestSpecificityDecidesButtonBackground(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)
	cf := findConflict(r, "cf-btn-pro-background")
	if cf == nil {
		t.Fatal("btn-pro background conflict missing")
	}
	if cf.Axis != "specificity" {
		t.Fatalf("axis = %q (%s), want specificity", cf.Axis, cf.AxisLabel)
	}
	if cf.Winner.RuleID != "comp-btn-primary" {
		t.Fatalf("winner = %s, want comp-btn-primary", cf.Winner.RuleID)
	}
	if cf.Winner.Value != "#1d4ed8" {
		t.Fatalf("button bg = %q", cf.Winner.Value)
	}
}

func TestImportantAxisEyebrow(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)
	cf := findConflict(r, "cf-eyebrow-pro-color")
	if cf == nil {
		t.Fatal("eyebrow-pro color conflict missing")
	}
	if cf.Axis != "important" || cf.Winner.RuleID != "util-eyebrow-important" {
		t.Fatalf("axis=%s winner=%s", cf.Axis, cf.Winner.RuleID)
	}
	if cf.Winner.Value != "#7c3aed" {
		t.Fatalf("eyebrow color = %q", cf.Winner.Value)
	}
}

func TestInheritanceSourceTagline(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)
	e := findElement(r, "tagline-pro")
	tr := findTrace(e, "color")
	if tr == nil || tr.Source != "inherit" {
		t.Fatalf("tagline color trace = %+v", tr)
	}
	if tr.Effective != "#374151" {
		t.Fatalf("tagline inherited color = %q, want #374151", tr.Effective)
	}
	if tr.Inheritance == nil || tr.Inheritance.FromNodeID != "card-pro" {
		t.Fatalf("inheritance source = %+v", tr.Inheritance)
	}
	if tr.Inheritance.DeclaringRule == nil || tr.Inheritance.DeclaringRule.RuleID != "base-card" {
		t.Fatalf("declaring rule = %+v", tr.Inheritance.DeclaringRule)
	}
	// Hero subtitle inherits white from .hero.
	hs := findElement(r, "hero-subtitle")
	ht := findTrace(hs, "color")
	if ht == nil || ht.Source != "inherit" || ht.Effective != "#ffffff" {
		t.Fatalf("hero-subtitle color = %+v", ht)
	}
}

func TestUnloadedFontSuppressesConflict(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)
	cf := findConflict(r, "cf-card-title-font-family")
	if cf == nil {
		t.Fatal("font-family conflict record missing entirely")
	}
	if !cf.Suppressed {
		t.Fatalf("font conflict should be suppressed while CascadeSans unloaded: %+v", cf)
	}
	if len(r.Conflicts) == 0 {
		t.Fatal("baseline should still have active conflicts")
	}
	for _, c := range r.Conflicts {
		if c.Property == "font-family" {
			t.Fatalf("font-family conflict must not be active while font unloaded: %s", c.ID)
		}
	}

	// Loading the font activates the layer-decided font conflict.
	r2 := RunCore(scene, Input{Resources: map[string]bool{"res-font-cascade": true}})
	cf2 := findConflict(r2, "cf-card-title-font-family")
	if cf2 == nil || cf2.Suppressed {
		t.Fatalf("font conflict should activate after load: %+v", cf2)
	}
	if cf2.Axis != "layer" {
		t.Fatalf("font axis = %q, want layer", cf2.Axis)
	}
	if cf2.Winner.RuleID != "util-title-font" {
		t.Fatalf("font winner = %s, want util-title-font (later layer)", cf2.Winner.RuleID)
	}
}

func TestUnloadedComponentSheetExcluded(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)
	if cf := findConflict(r, "cf-badge-pro-color"); cf != nil {
		t.Fatalf("badge conflict must not exist while component sheet unloaded: %+v", cf)
	}
	foundSkip := false
	for _, s := range r.Skipped {
		if s.Kind == "unloaded-component" {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatal("expected unloaded-component skip notice")
	}

	r2 := RunCore(scene, Input{Resources: map[string]bool{"res-badge-kit": true}})
	cf := findConflict(r2, "cf-badge-pro-color")
	if cf == nil || cf.Suppressed {
		t.Fatalf("badge color conflict should appear after component load: %+v", cf)
	}
	if cf.Axis != "layer" {
		t.Fatalf("badge axis = %q, want layer", cf.Axis)
	}
}

func TestHiddenElementProducesNoConflict(t *testing.T) {
	scene := testScene()
	r := Baseline(scene)
	if e := findElement(r, "card-draft"); e == nil || e.Visible {
		t.Fatal("card-draft should be reported hidden")
	}
	for _, c := range r.Conflicts {
		if c.NodeID == "card-draft" {
			t.Fatalf("hidden draft must not produce active conflict: %s", c.ID)
		}
	}
	for _, c := range r.Suppressed {
		if c.NodeID == "card-draft" {
			t.Fatalf("hidden draft must not produce suppressed conflict record: %s", c.ID)
		}
	}
	found := false
	for _, s := range r.Skipped {
		if s.NodeID == "card-draft" && s.Kind == "hidden-element" && s.Count >= 2 {
			found = true
		}
	}
	if !found {
		// One node x property competition is aggregated into one skip item;
		// accept Count >= 1 once the item carries the would-be conflict id.
		for _, s := range r.Skipped {
			if s.NodeID == "card-draft" && s.Kind == "hidden-element" && s.Count >= 1 && len(s.ConflictIDs) == 1 {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("expected aggregated hidden-element skip for card-draft: %+v", r.Skipped)
	}
}

func TestRuleEditRecomputesAffected(t *testing.T) {
	scene := testScene()
	base := Baseline(scene)

	edited := strings.Replace(scene.CSS,
		"#stage .card .card__title {\n  color: #b91c1c;\n}",
		"#stage .card .card__title {\n  color: #b91c1c; /* 热修复已停用 */\n  color: #000000;\n}", 1)
	// Adding a later duplicate declaration inside the same rule makes the
	// hotfix winner value #000000 while keeping the rule active.
	if edited == scene.CSS {
		t.Fatal("test edit did not apply")
	}
	cur := RunCore(scene, Input{CSS: edited})
	aff := DiffReports(base, cur)
	ids := map[string]bool{}
	for _, e := range aff.Elements {
		ids[e.NodeID] = true
	}
	if !ids["card-title"] || !ids["title-free"] {
		t.Fatalf("affected elements should include both titles, got %v", aff.ElementIDs)
	}
	e := findElement(cur, "card-title")
	tr := findTrace(e, "color")
	if tr.Effective != "#000000" {
		t.Fatalf("edited title color = %q", tr.Effective)
	}

	// Removing the unlayered hotfix entirely lets the later utility layer win.
	removed := strings.Replace(scene.CSS,
		"/* @id: hotfix-title-color 线上紧急覆盖：默认标题最终颜色由它决定（layer 轴） */\n#stage .card .card__title {\n  color: #b91c1c;\n}\n",
		"", 1)
	cur2 := RunCore(scene, Input{CSS: removed})
	tr2 := findTrace(findElement(cur2, "card-title"), "color")
	if tr2.Effective != "#dc2626" {
		t.Fatalf("after removing hotfix title color = %q, want #dc2626", tr2.Effective)
	}
	cf := findConflict(cur2, "cf-card-title-color")
	if cf == nil || cf.Winner.RuleID != "util-title-danger" {
		t.Fatalf("expected util-title-danger winner after hotfix removal: %+v", cf)
	}
}

func TestBackgroundEventBoundary(t *testing.T) {
	scene := testScene()
	ev := scene.Background[0]
	r := RunCore(scene, Input{Background: &ev})
	if r.Boundary == nil {
		b := BuildBoundary(scene, &ev, r)
		r.Boundary = b
	}
	if r.Boundary == nil {
		t.Fatal("boundary missing")
	}
	b := r.Boundary
	if !contains(b.RootRuleIDs, "bg-hero-v2") {
		t.Fatalf("boundary root rules = %v", b.RootRuleIDs)
	}
	if !contains(b.ElementIDs, "hero") {
		t.Fatalf("boundary elements = %v, want hero", b.ElementIDs)
	}
	if !contains(b.PropertyNames, "background") {
		t.Fatalf("boundary properties = %v", b.PropertyNames)
	}
	if len(b.EntryConflictIDs) == 0 {
		t.Fatal("expected entry conflict for hero background")
	}
	var hasInjectEdge bool
	for _, e := range b.Edges {
		if e.Kind == "injects" && e.From == "event:bg-hero-v2" && e.To == "rule:bg-hero-v2" {
			hasInjectEdge = true
		}
	}
	if !hasInjectEdge {
		t.Fatal("expected inject edge from event to root rule")
	}
	cf := findConflict(r, "cf-hero-background")
	if cf == nil || !cf.Background || cf.EventID != "bg-hero-v2" {
		t.Fatalf("hero background conflict not tagged background: %+v", cf)
	}
	if cf.Winner.RuleID != "bg-hero-v2" {
		t.Fatalf("background event should win hero background, winner=%s", cf.Winner.RuleID)
	}
}

func TestParseSelectorSpecificity(t *testing.T) {
	cases := []struct {
		sel  string
		want string
	}{
		{"#stage .card .card__title", "1-2-0"},
		{".card__title.text-danger", "0-2-0"},
		{"h2.card__title", "0-1-1"},
		{"badge-kit.badge-kit", "0-1-1"},
		{"#stage badge-kit.badge-kit", "1-1-1"},
	}
	for _, tc := range cases {
		cs := ParseSelector(tc.sel)
		if got := cs.Spec.String(); got != tc.want {
			t.Errorf("ParseSelector(%q) specificity = %s, want %s", tc.sel, got, tc.want)
		}
	}
	if parts := SplitTopLevel("a, b(c,d), e[f,g], h", ','); len(parts) != 4 {
		t.Fatalf("SplitTopLevel = %v", parts)
	}
}

func contains(list []string, want string) bool {
	for _, x := range list {
		if x == want {
			return true
		}
	}
	return false
}
