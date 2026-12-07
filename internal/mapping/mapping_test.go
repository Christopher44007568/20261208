package mapping

import (
	"errors"
	"testing"
)

func TestDetectSeedIsClean(t *testing.T) {
	rep := Detect(SeedTree(), SeedTargets(), SeedBindings())
	if !rep.CanApply {
		t.Fatalf("seed bindings should be clean, got %+v", rep.Conflicts)
	}
	if len(rep.AffectedFields) != 6 {
		t.Fatalf("want 6 affected fields, got %d", len(rep.AffectedFields))
	}
}

func TestDetectDuplicateTarget(t *testing.T) {
	bindings := []Binding{
		{LeafID: "l_name", TargetID: "t_customer_name"},
		{LeafID: "l_orderno", TargetID: "t_customer_name"}, // same target
		{LeafID: "l_age", TargetID: "t_customer_age"},
		{LeafID: "l_vip", TargetID: "t_is_vip"},
		{LeafID: "l_amount", TargetID: "t_amount"},
		{LeafID: "l_payday", TargetID: "t_pay_date"},
	}
	rep := Detect(SeedTree(), SeedTargets(), bindings)
	if rep.CanApply {
		t.Fatal("duplicate target must block apply")
	}
	if rep.Summary.DuplicateTargets != 1 || rep.Summary.MissingFields != 1 {
		t.Fatalf("want 1 duplicate and 1 missing (t_order_no), got %+v", rep.Summary)
	}
	if rep.Conflicts[0].Kind != KindDuplicate {
		t.Fatalf("first conflict kind = %q, want duplicate", rep.Conflicts[0].Kind)
	}
}

func TestDetectMissingRequired(t *testing.T) {
	bindings := []Binding{
		{LeafID: "l_name", TargetID: "t_customer_name"},
		{LeafID: "l_age", TargetID: "t_customer_age"},
		{LeafID: "l_vip", TargetID: "t_is_vip"},
		{LeafID: "l_orderno", TargetID: "t_order_no"},
		// required t_amount intentionally unmapped
		{LeafID: "l_payday", TargetID: "t_pay_date"},
	}
	rep := Detect(SeedTree(), SeedTargets(), bindings)
	if rep.Summary.MissingFields != 1 {
		t.Fatalf("want 1 missing field, got %d", rep.Summary.MissingFields)
	}
	found := false
	for _, c := range rep.Conflicts {
		if c.Kind == KindMissing && c.TargetID == "t_amount" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing conflict for t_amount not reported")
	}
}

func TestDetectTypeConflict(t *testing.T) {
	// number leaf -> bool target is incompatible; string target accepts any.
	bindings := []Binding{
		{LeafID: "l_name", TargetID: "t_customer_name"},
		{LeafID: "l_age", TargetID: "t_is_vip"}, // number -> bool, incompatible
		{LeafID: "l_vip", TargetID: ""},         // unmapped optional, no extra conflict
		{LeafID: "l_orderno", TargetID: "t_order_no"},
		{LeafID: "l_amount", TargetID: "t_amount"},
		{LeafID: "l_payday", TargetID: "t_pay_date"},
	}
	rep := Detect(SeedTree(), SeedTargets(), bindings)
	if rep.Summary.TypeConflicts != 1 {
		t.Fatalf("want 1 type conflict, got %d", rep.Summary.TypeConflicts)
	}
	c := rep.Conflicts[0]
	if c.Kind != KindType || c.Expected != "bool" || c.Actual != "number" {
		t.Fatalf("unexpected type conflict %+v", c)
	}
	if rep.CanApply {
		t.Fatal("type conflict must block apply")
	}
}

func TestReorderKeepsIdentitiesAndBindings(t *testing.T) {
	store := NewStore()
	before := store.State()
	originalOrder := []string{}
	for _, leaf := range before.Leaves {
		originalOrder = append(originalOrder, leaf.ID)
	}
	reversed := make([]string, len(originalOrder))
	for i, id := range originalOrder {
		reversed[len(originalOrder)-1-i] = id
	}
	view, err := store.Reorder(reversed)
	if err != nil {
		t.Fatalf("reorder: %v", err)
	}
	// Display order changed...
	for i, leaf := range view.Leaves {
		if leaf.ID != reversed[i] {
			t.Fatalf("position %d = %s, want %s", i, leaf.ID, reversed[i])
		}
	}
	// ...but confirmed bindings are still keyed by identity, not position.
	if len(view.Bindings) != len(before.Bindings) {
		t.Fatal("binding count changed after reorder")
	}
	bindingTarget := map[string]string{}
	for _, b := range view.Bindings {
		bindingTarget[b.LeafID] = b.TargetID
	}
	for _, b := range before.Bindings {
		if bindingTarget[b.LeafID] != b.TargetID {
			t.Fatalf("binding for %s rebound after drag", b.LeafID)
		}
	}
}

func TestApplyConflictBlockedAndUndoRestores(t *testing.T) {
	store := NewStore()
	bad := []Binding{
		{LeafID: "l_name", TargetID: "t_customer_name"},
		{LeafID: "l_age", TargetID: "t_customer_age"},
		{LeafID: "l_vip", TargetID: "t_is_vip"},
		{LeafID: "l_orderno", TargetID: "t_order_no"},
		{LeafID: "l_amount", TargetID: ""}, // missing required t_amount
		{LeafID: "l_payday", TargetID: "t_pay_date"},
	}
	_, _, err := store.Apply(bad, "toolbar", "e1")
	if !errors.Is(err, ErrConflicts) {
		t.Fatalf("want ErrConflicts, got %v", err)
	}
	if len(store.History()) != 0 {
		t.Fatal("blocked apply must not write history")
	}

	if _, _, err := store.Apply(SeedBindings(), "drawer", "e2"); err != nil {
		t.Fatalf("clean apply: %v", err)
	}
	hist := store.History()
	if len(hist) != 1 || hist[0].Source != "drawer" || !hist[0].Undoable {
		t.Fatalf("unexpected history %+v", hist)
	}
	restored, err := store.Undo()
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if len(restored.Bindings) != len(SeedBindings()) {
		t.Fatal("undo did not restore original bindings")
	}
	if store.History()[0].Undoable {
		t.Fatal("history entry must be marked non-undoable but remain visible")
	}
}

func TestValidateBindingsRejectsUnknownIdentity(t *testing.T) {
	store := NewStore()
	if err := store.ValidateBindings([]Binding{{LeafID: "ghost", TargetID: "t_amount"}}); err == nil {
		t.Fatal("unknown leaf identity must be rejected")
	}
	if err := store.ValidateBindings([]Binding{{LeafID: "l_age", TargetID: "nope"}}); err == nil {
		t.Fatal("unknown target must be rejected")
	}
}
