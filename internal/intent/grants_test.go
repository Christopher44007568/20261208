package intent

import "testing"

func TestGrantBoundToAttributesAndSession(t *testing.T) {
	store := NewGrantStore()
	snap := sampleSnapshot()

	grant := store.Remember("ses-a", snap)
	if grant.Status != GrantActive || grant.Decision != "allow" {
		t.Fatalf("unexpected grant: %+v", grant)
	}
	if got := store.ActiveFor("ses-a", snap); got == nil || got.ID != grant.ID {
		t.Fatal("matching snapshot should resolve the active grant")
	}
	if store.ActiveFor("ses-b", snap) != nil {
		t.Fatal("grants must be isolated by session")
	}

	changed := snap
	changed.SourceChain = append([]SourceHop(nil), snap.SourceChain...)
	changed.SourceChain[0].URL = "https://mirror.example.org/new-entry"
	if store.ActiveFor("ses-a", changed) != nil {
		t.Fatal("grant must not match a snapshot with a changed source chain")
	}

	invalidated := store.InvalidateLinkGrants("ses-a", snap.LinkID, changed.Fingerprint(), "source changed")
	if len(invalidated) != 1 || invalidated[0].Status != GrantInvalidated {
		t.Fatalf("expected one invalidated grant, got %+v", invalidated)
	}
	if store.ActiveFor("ses-a", snap) != nil {
		t.Fatal("old grant must no longer be active after source change")
	}

	list := store.ListSession("ses-a")
	if len(list) != 1 || list[0].InvalidReason == "" {
		t.Fatalf("grant list should retain invalidation reason: %+v", list)
	}
}

func TestRememberReplacesFingerprintGrant(t *testing.T) {
	store := NewGrantStore()
	snap := sampleSnapshot()
	first := store.Remember("ses-c", snap)

	changed := snap
	changed.SizeBytes = snap.SizeBytes + 10
	second := store.Remember("ses-c", changed)
	if first.ID == second.ID {
		t.Fatal("different fingerprint should create a distinct grant")
	}
	if store.ActiveFor("ses-c", snap) != nil {
		t.Fatal("previous attribute-bound grant should be invalidated by Remember for same link")
	}
	if store.ActiveFor("ses-c", changed) == nil {
		t.Fatal("new grant should be active")
	}
}
