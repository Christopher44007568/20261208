package review

import (
	"errors"
	"testing"
)

func TestStaleSessionCallbackCannotTouchCurrentContent(t *testing.T) {
	s := dependentStore()
	oldEpoch := s.Epoch()

	dec, _, err := s.Decide("u1", "first", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}

	// UI restored from an old version: a new session begins.
	newEpoch := s.RestoreSession()
	if newEpoch <= oldEpoch {
		t.Fatalf("epoch must advance, old=%d new=%d", oldEpoch, newEpoch)
	}

	// A callback from the old session arrives late: it must be rejected.
	if _, err := s.ApplyReceipt(Receipt{Epoch: oldEpoch, OpID: dec.OpID, Success: true}); !errors.Is(err, ErrStaleEpoch) {
		t.Fatalf("stale callback must be rejected, got %v", err)
	}
	// And the current content must be untouched by the old session.
	for _, d := range s.Decisions() {
		if d.State == DecisionConfirmed {
			t.Fatalf("stale callback confirmed a decision: %+v", d)
		}
	}
}

func TestFailureReceiptNeverDisplaysSuccess(t *testing.T) {
	s := dependentStore()
	epoch := s.Epoch()

	// Two concurrent edits race; both operations are in flight.
	dec1, _, err := s.Decide("u1", "first", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	dec2, _, err := s.Decide("u1", "last", "v1", s.Revision())
	if err != nil {
		t.Fatal(err)
	}

	// The failure receipt for the first op arrives: it must surface as
	// failed, never as success.
	got, err := s.ApplyReceipt(Receipt{Epoch: epoch, OpID: dec1.OpID, Success: false})
	if err != nil {
		t.Fatal(err)
	}
	if got.State != DecisionFailed {
		t.Fatalf("failure receipt must not show success, got %q", got.State)
	}

	// The second op's success receipt still confirms only its own field.
	got2, err := s.ApplyReceipt(Receipt{Epoch: epoch, OpID: dec2.OpID, Success: true})
	if err != nil {
		t.Fatal(err)
	}
	if got2.State != DecisionConfirmed {
		t.Fatalf("second op should confirm, got %q", got2.State)
	}

	// A retried failure receipt for the first op must not flip it either.
	again, err := s.ApplyReceipt(Receipt{Epoch: epoch, OpID: dec1.OpID, Success: false})
	if err != nil {
		t.Fatal(err)
	}
	if again.State != DecisionFailed {
		t.Fatalf("retried failure receipt changed state to %q", again.State)
	}
}

func TestReceiptRetryIsIdempotent(t *testing.T) {
	s := dependentStore()
	dec, _, err := s.Decide("u1", "first", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	r := Receipt{Epoch: s.Epoch(), OpID: dec.OpID, Success: true}
	if _, err := s.ApplyReceipt(r); err != nil {
		t.Fatal(err)
	}
	rev := s.Revision()
	got, err := s.ApplyReceipt(r) // retried delivery
	if err != nil {
		t.Fatal(err)
	}
	if got.State != DecisionConfirmed || s.Revision() != rev {
		t.Fatalf("receipt retry must be a no-op, state=%q rev=%d->%d", got.State, rev, s.Revision())
	}
}
