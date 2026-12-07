package outline

import "testing"

func linkTarget(t *testing.T, s *Store, linkID string) string {
	t.Helper()
	st := s.State()
	for _, f := range st.Files {
		var walk func(ns []*Node) string
		walk = func(ns []*Node) string {
			for _, n := range ns {
				for _, l := range n.Links {
					if l.ID == linkID {
						return l.Target
					}
				}
				if r := walk(n.Children); r != "" {
					return r
				}
			}
			return ""
		}
		if r := walk(f.Root); r != "" {
			return r
		}
	}
	t.Fatalf("link %s not found", linkID)
	return ""
}

func TestCrossChapterMoveFixesRefs(t *testing.T) {
	s := Seed()
	// Move "install" from guide.md#intro/setup to api.md under "ref".
	_, affected, err := s.Apply(MoveOp{
		NodeID: "n-install", NewFileID: "f-api", NewParentID: "n-ref", Index: 0,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := linkTarget(t, s, "l-adv-install"); got != "api.md#ref/install" {
		t.Fatalf("link not fixed, got %q", got)
	}
	if len(affected) != 1 || affected[0].LinkID != "l-adv-install" {
		t.Fatalf("unexpected affected: %+v", affected)
	}
	// Unrelated links untouched (incremental recompute).
	if got := linkTarget(t, s, "l-install-basic"); got != "guide.md#usage/basic" {
		t.Fatalf("unrelated link changed: %q", got)
	}
}

func TestCollapsedTargetsParticipate(t *testing.T) {
	s := Seed()
	collapsed := map[string]bool{"n-advanced": true}
	_, affected, err := s.Preview(MoveOp{
		NodeID: "n-install", NewFileID: "f-api", NewParentID: "n-ref", Index: 0,
	}, collapsed)
	if err != nil {
		t.Fatal(err)
	}
	if len(affected) != 1 || !affected[0].InCollapsed {
		t.Fatalf("collapsed link missing from preview: %+v", affected)
	}
	// Preview must not mutate.
	if got := linkTarget(t, s, "l-adv-install"); got != "guide.md#intro/setup/install" {
		t.Fatalf("preview mutated state: %q", got)
	}
}

func TestFailedMoveLeavesNoHalfStructure(t *testing.T) {
	s := Seed()
	before := s.State()
	// Moving a chapter into its own descendant must fail.
	_, _, err := s.Apply(MoveOp{
		NodeID: "n-intro", NewFileID: "f-guide", NewParentID: "n-install", Index: 0,
	}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	after := s.State()
	if after.Version != before.Version {
		t.Fatalf("version changed on failure: %d -> %d", before.Version, after.Version)
	}
	if got := linkTarget(t, s, "l-adv-install"); got != "guide.md#intro/setup/install" {
		t.Fatalf("state corrupted after failed move: %q", got)
	}
}

func TestUndoRestoresHierarchyOrderAndLinks(t *testing.T) {
	s := Seed()
	if _, _, err := s.Apply(MoveOp{
		NodeID: "n-install", NewFileID: "f-api", NewParentID: "n-ref", Index: 0, LevelDelta: -1,
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if got := st.Files[0].Root[0].Children[0].Children[0].ID; got != "n-install" {
		t.Fatalf("hierarchy not restored, got %q", got)
	}
	if lv := st.Files[0].Root[0].Children[0].Children[0].Level; lv != 3 {
		t.Fatalf("level not restored, got %d", lv)
	}
	if got := linkTarget(t, s, "l-adv-install"); got != "guide.md#intro/setup/install" {
		t.Fatalf("link not restored: %q", got)
	}
}

func TestChangesSinceKeepsEvidence(t *testing.T) {
	s := Seed()
	base := s.State().Version
	if _, _, err := s.Apply(MoveOp{
		NodeID: "n-basic", NewFileID: "f-guide", NewParentID: "", Index: 0,
	}, nil); err != nil {
		t.Fatal(err)
	}
	v, log := s.ChangesSince(base)
	if v != base+1 || len(log) != 1 || log[0].Kind != "move" {
		t.Fatalf("bad changelog: v=%d log=%+v", v, log)
	}
}
