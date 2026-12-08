package sim

import (
	"encoding/json"
	"testing"
	"time"
)

func fastSim(t *testing.T) *Sim {
	t.Helper()
	s := New()
	s.SetSleeper(func(time.Duration) {})
	return s
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func TestHealthyWriteStoresItemAndLogsAttempt(t *testing.T) {
	s := fastSim(t)
	res := s.Write(WriteRequest{IdempotencyKey: "i1", Key: "k1", Value: mustJSON(t, map[string]string{"a": "1"})})
	if !res.OK || res.Replay {
		t.Fatalf("unexpected result: %+v", res)
	}
	state := s.Snapshot()
	if len(state.Items) != 1 || state.Items[0].Key != "k1" || state.Items[0].Revision != 1 {
		t.Fatalf("bad items: %+v", state.Items)
	}
	if len(state.Requests) != 1 || !state.Requests[0].Applied || state.Requests[0].Outcome != "applied" {
		t.Fatalf("bad requests: %+v", state.Requests)
	}
	if state.Stats.AppliedWrites != 1 {
		t.Fatalf("stats: %+v", state.Stats)
	}
	if state.Stats.Items != 1 || state.Stats.Requests != 1 {
		t.Fatalf("derived counters wrong: %+v", state.Stats)
	}
}

func TestTimeoutOnceResendAppliesExactlyOnce(t *testing.T) {
	s := fastSim(t)
	s.ConfigureFault(Fault{Scope: "key", Key: "k-timeout", Mode: ModeTimeoutOnce, DelayMS: 1})

	first := s.Write(WriteRequest{IdempotencyKey: "idem-timeout", Key: "k-timeout", Value: mustJSON(t, "draft-v1")})
	if !first.OK || first.Replay {
		t.Fatalf("first attempt should apply: %+v", first)
	}
	second := s.Write(WriteRequest{IdempotencyKey: "idem-timeout", Key: "k-timeout", Value: mustJSON(t, "draft-v1")})
	if !second.OK || !second.Replay {
		t.Fatalf("resend should replay deduped result: %+v", second)
	}

	state := s.Snapshot()
	if len(state.Items) != 1 {
		t.Fatalf("idempotent resend must not create a second item, got %d", len(state.Items))
	}
	if state.Items[0].Revision != 1 {
		t.Fatalf("revision must stay 1, got %d", state.Items[0].Revision)
	}
	if len(state.Requests) != 2 {
		t.Fatalf("expected 2 logged attempts, got %d", len(state.Requests))
	}
	if !state.Requests[0].Applied || state.Requests[1].Applied {
		t.Fatalf("only first attempt applied: %+v %+v", state.Requests[0], state.Requests[1])
	}
	if state.Stats.DedupedResends != 1 || state.Stats.AppliedWrites != 1 {
		t.Fatalf("bad stats: %+v", state.Stats)
	}
}

func TestTimeoutAlwaysKeepsSingleAppliedItemAcrossResends(t *testing.T) {
	s := fastSim(t)
	s.ConfigureFault(Fault{Scope: "key", Key: "k-lost", Mode: ModeTimeoutAlways, DelayMS: 1})

	for i := 0; i < 2; i++ {
		res := s.Write(WriteRequest{IdempotencyKey: "idem-lost", Key: "k-lost", Value: mustJSON(t, "x")})
		if !res.OK {
			t.Fatalf("server-side processing still succeeds: %+v", res)
		}
	}
	state := s.Snapshot()
	if len(state.Items) != 1 || state.Items[0].Revision != 1 {
		t.Fatalf("timeout retries must not duplicate apply: %+v", state.Items)
	}
	if len(state.Requests) != 2 && state.Requests[1].Outcome != "deduped" {
		t.Fatalf("expected two attempts with second deduped, got %+v", state.Requests)
	}
}

func TestQuotaAndPrivacyRejectionsStoreNothing(t *testing.T) {
	cases := []struct {
		mode string
		code string
	}{
		{ModeQuota, CodeQuota},
		{ModePrivacy, CodePrivacy},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			s := fastSim(t)
			s.ConfigureFault(Fault{Scope: "global", Mode: tc.mode})
			res := s.Write(WriteRequest{IdempotencyKey: "idem-fail", Key: "k-fail", Value: mustJSON(t, "x")})
			if res.OK || res.Code != tc.code {
				t.Fatalf("expected code %s, got %+v", tc.code, res)
			}
			if res.HTTPStatus < 400 {
				t.Fatalf("expected error HTTP status, got %d", res.HTTPStatus)
			}
			state := s.Snapshot()
			if len(state.Items) != 0 {
				t.Fatalf("rejected write must not be stored: %+v", state.Items)
			}
			if state.Stats.RejectedWrites != 1 {
				t.Fatalf("rejection not counted: %+v", state.Stats)
			}

			// Clearing the fault and retrying the same idempotency key works:
			// a permanent rejection never created a terminal record.
			s.ClearFaults("")
			ok := s.Write(WriteRequest{IdempotencyKey: "idem-fail", Key: "k-fail", Value: mustJSON(t, "x")})
			if !ok.OK || ok.Replay {
				t.Fatalf("retry after recovery should apply fresh: %+v", ok)
			}
		})
	}
}

func TestFlaky503SucceedsAfterConfiguredFailures(t *testing.T) {
	s := fastSim(t)
	s.ConfigureFault(Fault{Scope: "key", Key: "k-flaky", Mode: ModeFlaky503, FailAttempts: 1})

	first := s.Write(WriteRequest{IdempotencyKey: "idem-flaky", Key: "k-flaky", Value: mustJSON(t, "y")})
	if first.OK || first.Code != CodeTransient || first.HTTPStatus != 503 {
		t.Fatalf("first attempt should be transient 503: %+v", first)
	}
	second := s.Write(WriteRequest{IdempotencyKey: "idem-flaky", Key: "k-flaky", Value: mustJSON(t, "y")})
	if !second.OK {
		t.Fatalf("resend after flaky failure should succeed: %+v", second)
	}
	state := s.Snapshot()
	if len(state.Requests) != 2 || state.Requests[0].Outcome != "transient-503" || !state.Requests[1].Applied {
		t.Fatalf("unexpected log: %+v", state.Requests)
	}
}

func TestResetClearsDataAndFaults(t *testing.T) {
	s := fastSim(t)
	s.ConfigureFault(Fault{Scope: "global", Mode: ModeQuota})
	s.Write(WriteRequest{IdempotencyKey: "i", Key: "k", Value: mustJSON(t, "z")})
	state := s.Reset()
	if len(state.Items) != 0 || len(state.Requests) != 0 {
		t.Fatalf("reset should clear data: %+v", state)
	}
	if state.Faults.Global.Mode != ModeOK || len(state.Faults.Keys) != 0 {
		t.Fatalf("reset should clear faults: %+v", state.Faults)
	}
}

func TestPerKeyFaultPrecedenceOverGlobal(t *testing.T) {
	s := fastSim(t)
	s.ConfigureFault(Fault{Scope: "global", Mode: ModeQuota})
	s.ConfigureFault(Fault{Scope: "key", Key: "healthy-key", Mode: ModeOK})

	if res := s.Write(WriteRequest{IdempotencyKey: "i1", Key: "healthy-key", Value: mustJSON(t, 1)}); !res.OK {
		t.Fatalf("key rule should override global quota: %+v", res)
	}
	if res := s.Write(WriteRequest{IdempotencyKey: "i2", Key: "blocked-key", Value: mustJSON(t, 1)}); res.OK || res.Code != CodeQuota {
		t.Fatalf("global quota should apply to other keys: %+v", res)
	}
}

func TestRealDelayIsHonored(t *testing.T) {
	s := New() // real sleeper
	s.ConfigureFault(Fault{Scope: "key", Key: "slow", Mode: ModeTimeoutOnce, DelayMS: 30})
	start := time.Now()
	res := s.Write(WriteRequest{IdempotencyKey: "i", Key: "slow", Value: mustJSON(t, 1)})
	if !res.OK {
		t.Fatalf("write failed: %+v", res)
	}
	if d := time.Since(start); d < 25*time.Millisecond {
		t.Fatalf("expected delay ~30ms, got %v", d)
	}
}
