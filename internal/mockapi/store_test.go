package mockapi

import (
	"sync"
	"testing"
)

func TestScenarioFailsThenSucceeds(t *testing.T) {
	store := NewStore()
	store.SetScenario("asset-a", Scenario{FailTimes: 2, Status: 503})

	want := []bool{true, true, false, false}
	for i, shouldFail := range want {
		fail, status, _ := store.Acquire("sess-1", "asset-a")
		if fail != shouldFail {
			t.Fatalf("attempt %d: fail=%v want %v", i, fail, shouldFail)
		}
		if shouldFail && status != 503 {
			t.Fatalf("attempt %d: status=%d want 503", i, status)
		}
	}
}

func TestSessionIsolation(t *testing.T) {
	store := NewStore()
	store.SetScenario("asset-b", Scenario{FailTimes: 1, Status: 500})

	// Session A consumes its single failure.
	if fail, _, _ := store.Acquire("A", "asset-b"); !fail {
		t.Fatal("session A first attempt should fail")
	}
	// Session B must still observe an independent failure.
	if fail, _, _ := store.Acquire("B", "asset-b"); !fail {
		t.Fatal("session B must be isolated and also fail once")
	}
	if fail, _, _ := store.Acquire("A", "asset-b"); fail {
		t.Fatal("session A second attempt should succeed")
	}
	if fail, _, _ := store.Acquire("B", "asset-b"); fail {
		t.Fatal("session B second attempt should succeed")
	}
}

func TestConcurrentSessionsAreIsolated(t *testing.T) {
	store := NewStore()
	store.SetScenario("hot", Scenario{FailTimes: 3, Status: 503})

	const sessions = 16
	var wg sync.WaitGroup
	for i := 0; i < sessions; i++ {
		wg.Add(1)
		go func(session string) {
			defer wg.Done()
			failures := 0
			for attempt := 0; attempt < 8; attempt++ {
				fail, _, _ := store.Acquire(session, "hot")
				if fail {
					failures++
				}
			}
			if failures != 3 {
				t.Errorf("session %s saw %d failures, want 3",
					session, failures)
			}
		}("sess-" + string(rune('a'+i)))
	}
	wg.Wait()
}

func TestResetSession(t *testing.T) {
	store := NewStore()
	store.SetScenario("asset-c", Scenario{FailTimes: 5, Status: 500})
	_, _, _ = store.Acquire("sess-9", "asset-c")
	store.ResetSession("sess-9")

	if fail, _, _ := store.Acquire("sess-9", "asset-c"); !fail {
		t.Fatal("after reset the full failure budget must be restored")
	}
}
