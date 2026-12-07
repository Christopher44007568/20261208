package merge

import (
	"errors"
	"testing"

	"termalias/term"
)

func buildGroups() []term.ConflictGroup {
	return []term.ConflictGroup{
		{
			ID: "g1", ConceptID: "c1", Module: "m1", Language: "en",
			Status: term.StatusPending,
			Aliases: []term.Alias{
				{ConceptID: "c1", Module: "m1", Language: "en", Surface: "Account",
					TextRefs: []term.TextRef{{Location: "a", Excerpt: "x"}}},
				{ConceptID: "c1", Module: "m1", Language: "en", Surface: "acct",
					TextRefs: []term.TextRef{{Location: "b", Excerpt: "y"}}},
			},
		},
	}
}

func TestMergeRetainsAllMappingsAndTexts(t *testing.T) {
	svc := NewService(buildGroups(), nil)
	if _, err := svc.Merge("g1", "Account", []string{"Account", "acct"}); err != nil {
		t.Fatal(err)
	}
	g, _ := svc.Group("g1")
	if g.Status != term.StatusMerged || g.Canonical != "Account" {
		t.Fatalf("merge not applied: %+v", g)
	}
	if len(g.Aliases) != 2 || len(g.AffectedTexts()) != 2 {
		t.Fatal("merge must retain every original alias and text reference")
	}

	if _, err := svc.Undo("g1"); err != nil {
		t.Fatal(err)
	}
	g, _ = svc.Group("g1")
	if g.Status != term.StatusPending {
		t.Fatalf("undo must restore pending, got %s", g.Status)
	}
	if len(g.Aliases) != 2 || len(g.AffectedTexts()) != 2 {
		t.Fatal("undo must not lose alias provenance or texts")
	}
	events := svc.Events()
	if len(events) != 2 || events[0].Kind != "merge" || events[1].Kind != "undo" {
		t.Fatalf("expected merge then undo events, got %+v", events)
	}
}

func TestUndoRejectedWhenNotMerged(t *testing.T) {
	svc := NewService(buildGroups(), nil)
	if _, err := svc.Undo("g1"); !errors.Is(err, ErrNotMerged) {
		t.Fatalf("expected ErrNotMerged, got %v", err)
	}
}

func TestHomonymGuardBlocksMerge(t *testing.T) {
	groups := buildGroups()
	homonyms := []term.Homonym{
		{Module: "m1", Language: "en", Surface: "acct", Concepts: []string{"c1", "c9"}},
	}
	svc := NewService(groups, homonyms)
	_, err := svc.Merge("g1", "Account", []string{"Account", "acct"})
	var he *HomonymError
	if !errors.As(err, &he) {
		t.Fatalf("expected HomonymError, got %v", err)
	}
	g, _ := svc.Group("g1")
	if g.Status == term.StatusMerged {
		t.Fatal("blocked merge must not change group status")
	}
}

func TestMergeRejectsUnknownCanonical(t *testing.T) {
	svc := NewService(buildGroups(), nil)
	if _, err := svc.Merge("g1", "Nope", []string{"Account"}); !errors.Is(err, ErrCanonicalAbsent) {
		t.Fatalf("expected ErrCanonicalAbsent, got %v", err)
	}
}
