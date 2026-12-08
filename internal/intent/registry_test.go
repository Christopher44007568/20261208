package intent

import (
	"errors"
	"testing"
)

func TestRegistryRevisionConflictDoesNotPickVersion(t *testing.T) {
	reg := NewRegistry()
	snapV1 := sampleSnapshot()
	intent, created := reg.CreateOpen("ses-1", "link-1", "tok-1", "/mockapi/t/x", snapV1, "prepare")
	if !created || intent.Revision != 1 {
		t.Fatalf("expected new intent at revision 1, got %+v created=%v", intent, created)
	}

	// Repeated prepare for the same session+link resumes the same aggregate.
	resumed, createdAgain := reg.CreateOpen("ses-1", "link-1", "tok-1", "/mockapi/t/x", snapV1, "prepare")
	if createdAgain || resumed.ID != intent.ID {
		t.Fatalf("duplicate prepare must reuse open intent: %+v created=%v", resumed, createdAgain)
	}

	snapV2 := snapV1
	snapV2.SourceChain = append([]SourceHop(nil), snapV1.SourceChain...)
	snapV2.SourceChain[0].Domain = "mirror.example.org"
	snapV2.SourceChain[0].URL = "https://mirror.example.org/x"
	advanced, err := reg.Advance(intent.ID, "tok-2", "/mockapi/t/y", snapV2, "concurrent")
	if err != nil || advanced.Revision != 2 || len(advanced.Versions) != 2 {
		t.Fatalf("advance failed: %v %+v", err, advanced)
	}

	current, revErr := reg.CheckRevision(intent.ID, 1)
	var conflict *RevisionConflict
	if !errors.As(revErr, &conflict) || conflict == nil {
		t.Fatal("stale revision must produce a conflict")
	}
	if conflict.YourRevision != 1 || conflict.CurrentRevision != 2 {
		t.Fatalf("unexpected conflict versions: %+v", conflict)
	}
	if conflict.CurrentFingerprint != snapV2.Fingerprint() || conflict.YourFingerprint != snapV1.Fingerprint() {
		t.Fatal("conflict must carry both fingerprints")
	}
	appErr := conflict.AsAppError()
	if appErr.Status != 409 || appErr.Code != CodeVersionConflict {
		t.Fatalf("conflict must map to 409 VERSION_CONFLICT, got %+v", appErr)
	}
	if current.Revision != 2 {
		t.Fatal("registry must keep current version 2; caller must choose explicitly")
	}

	if _, ok := reg.CheckRevision(intent.ID, 2); ok != nil {
		t.Fatal("current revision must pass")
	}

	canceled, markErr := reg.MarkState(intent.ID, StateCanceled, "")
	if markErr != nil || canceled.State != StateCanceled {
		t.Fatalf("mark canceled failed: %v", markErr)
	}
	if _, ok := reg.OpenFor("ses-1", "link-1"); ok {
		t.Fatal("canceled intent must no longer be open")
	}
}
