package server

import (
	"testing"
)

func TestOneShotTimeoutThenSuccess(t *testing.T) {
	svc := NewService(5, 1)

	first := svc.NextCall("s1", "/api/async")
	if !first.TimedOut || first.Status != 504 {
		t.Fatalf("first call must time out, got %+v", first)
	}

	second := svc.NextCall("s1", "/api/async")
	if second.TimedOut || second.Status != 200 {
		t.Fatalf("second call must succeed, got %+v", second)
	}

	third := svc.NextCall("s1", "/api/async")
	if third.TimedOut {
		t.Fatalf("only one timeout per session, got %+v", third)
	}

	logs := svc.Logs()
	if len(logs) != 3 {
		t.Fatalf("expected 3 log entries, got %d", len(logs))
	}
	if logs[0].Attempt != 1 || logs[1].Attempt != 2 || logs[2].Attempt != 3 {
		t.Fatalf("attempt numbering wrong: %+v", logs)
	}
}

func TestSessionsAreIndependent(t *testing.T) {
	svc := NewService(5, 1)

	if plan := svc.NextCall("a", "/api/async"); !plan.TimedOut {
		t.Fatal("session a first call should time out")
	}
	if plan := svc.NextCall("b", "/api/async"); !plan.TimedOut {
		t.Fatal("session b first call should time out independently")
	}
	if plan := svc.NextCall("a", "/api/async"); plan.TimedOut {
		t.Fatal("session a second call should succeed")
	}

	status := svc.Status("a")
	if status.Calls != 2 || status.TimeoutPending {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestReplayReopensTimeoutAndClearsOldLogs(t *testing.T) {
	svc := NewService(5, 1)

	svc.NextCall("s1", "/api/async") // timeout
	svc.NextCall("s1", "/api/async") // success
	svc.NextCall("other", "/api/async")

	status := svc.Replay("s1")
	if !status.TimeoutPending || status.Calls != 0 || status.Replays != 0 {
		t.Fatalf("replay did not reset session state: %+v", status)
	}

	logs := svc.Logs()
	if len(logs) != 1 || logs[0].Session != "other" {
		t.Fatalf("replay must drop only the target session logs: %+v", logs)
	}

	again := svc.NextCall("s1", "/api/async")
	if !again.TimedOut {
		t.Fatal("the replayed scenario must reproduce one timeout")
	}
	after := svc.NextCall("s1", "/api/async")
	if after.TimedOut {
		t.Fatal("replay only allows a single timeout")
	}
}

func TestResetWipesEverything(t *testing.T) {
	svc := NewService(5, 1)
	svc.NextCall("s1", "/api/async")
	svc.Reset()

	if logs := svc.Logs(); len(logs) != 0 {
		t.Fatalf("reset should clear logs, got %+v", logs)
	}
	if plan := svc.NextCall("s1", "/api/async"); !plan.TimedOut {
		t.Fatal("fresh session after reset must start with a timeout")
	}
}
