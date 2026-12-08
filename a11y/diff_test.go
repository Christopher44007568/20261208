package a11y

import (
	"testing"
)

func TestOrderCaseDiffAlignment(t *testing.T) {
	sample := orderCase()
	diffs, summary := calcDiff(sample.Before, sample.After)
	if summary.Total == 0 {
		t.Fatal("expected order fixture to contain differences")
	}
	if summary.Conflict != 1 {
		t.Fatalf("expected one ambiguous duplicate-name conflict, got %d", summary.Conflict)
	}
	var moved, roleChanged, duplicate *Diff
	for i := range diffs {
		switch diffs[i].ID {
		case "d-link-contact-link-contact":
			moved = &diffs[i]
		case "d-status-delivery-status-delivery":
			roleChanged = &diffs[i]
		case "added-btn-track-secondary":
			duplicate = &diffs[i]
		}
	}
	if moved == nil || len(moved.Fields) == 0 || moved.Fields[0].Field != "parent" {
		t.Fatal("moved contact link should align across parents and report a parent change")
	}
	if roleChanged == nil || roleChanged.Kind != "role" {
		t.Fatal("delivery status should align by name and report a role change")
	}
	if duplicate == nil || !duplicate.Conflict {
		t.Fatal("duplicate tracking action should be surfaced as a conflict")
	}
	foundRemoved := false
	for _, diff := range diffs {
		if diff.Kind == "removed" {
			foundRemoved = true
		}
	}
	if !foundRemoved {
		t.Fatal("expected the removed delivery note to be surfaced")
	}
}

func TestCheckoutDiffFindsDuplicateConflict(t *testing.T) {
	sample := checkoutCase()
	diffs, summary := calcDiff(sample.Before, sample.After)
	if len(diffs) < 6 {
		t.Fatalf("expected several checkout differences, got %d", len(diffs))
	}
	if summary.Conflict == 0 {
		t.Fatal("expected duplicate coupon buttons to produce an alignment conflict")
	}
}

func TestAccountCaseIsClean(t *testing.T) {
	sample := accountCase()
	diffs, summary := calcDiff(sample.Before, sample.After)
	if len(diffs) != 0 || summary.Total != 0 {
		t.Fatalf("expected clean account fixture, got %d differences", len(diffs))
	}
}

func TestSameBusinessNumberCanBeReset(t *testing.T) {
	service := NewService()
	first, err := service.Get("WO-2026-0801", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Diffs) < 8 {
		t.Fatalf("expected rich sample diffs, got %d", len(first.Diffs))
	}
	second, err := service.Get("WO-2026-0801", true)
	if err != nil {
		t.Fatal(err)
	}
	if second.Revision != 1 || len(second.Diffs) != len(first.Diffs) {
		t.Fatal("reset should restore the same deterministic snapshot")
	}
}

func TestFixRecalculatesAndKeepsHistory(t *testing.T) {
	service := NewService()
	before, err := service.Get("WO-2026-0801", true)
	if err != nil {
		t.Fatal(err)
	}
	var target Diff
	for _, diff := range before.Diffs {
		if diff.ID == "d-input-recipient-input-recipient" {
			target = diff
			break
		}
	}
	if target.ID == "" {
		t.Fatal("expected recipient state diff")
	}
	after, err := service.Fix("WO-2026-0801", target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != 2 || after.Summary.Fixed != 1 {
		t.Fatal("fix should increment revision and fixed count")
	}
	if len(after.Diffs) != len(before.Diffs)-1 {
		t.Fatal("fixed diff should disappear from the active diff set")
	}
	if len(after.History) < 2 || len(after.History[0].Archived) != len(before.Diffs) {
		t.Fatal("pre-fix diff snapshot must be archived")
	}
	if len(after.History[0].Recalculated) == 0 {
		t.Fatal("fix should report the recalculated subtree")
	}
}

func TestFixAddedNodeClearsConflict(t *testing.T) {
	service := NewService()
	before, err := service.Get("WO-2026-0801", true)
	if err != nil {
		t.Fatal(err)
	}
	after, err := service.Fix("WO-2026-0801", "added-btn-track-secondary")
	if err != nil {
		t.Fatal(err)
	}
	if after.Summary.Conflict != 0 {
		t.Fatal("removing the duplicate tracking action should clear the conflict")
	}
	if len(after.Diffs) != len(before.Diffs)-1 {
		t.Fatal("added duplicate should be removed from active diffs")
	}
}
