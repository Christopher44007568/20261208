package app

import (
	"sync"
	"testing"
)

func TestEndToEndSourceChangeInvalidatesOldGrantAndReleasesTemp(t *testing.T) {
	h := newHarness(t)
	session := "sess-source"

	// First confirmation with "remember" binds a grant to fingerprint v1.
	intentOne, revOne, fpOne, _, _ := preparePack(t, h, session)
	status, confirmed := h.call("POST", "/api/intents/"+intentOne+"/confirm", session, map[string]any{
		"revision": revOne, "remember": true, "idempotencyKey": "src-key-1",
	})
	if status != 200 {
		t.Fatalf("initial confirm failed: %d %v", status, confirmed)
	}

	// A new dialog for the same attributes restores the session grant.
	intentTwo, revTwo, _, _, tempURLTwo := preparePack(t, h, session)

	// The upstream source provenance changes.
	status, scenario := h.call("POST", "/mockapi/scenario", session, map[string]any{
		"mode": "source-changed", "targetLinkId": packLink,
	})
	if status != 200 {
		t.Fatalf("set scenario failed: %d %v", status, scenario)
	}

	// Confirming the old version must be rejected as SOURCE_CHANGED, not
	// silently accepted against whichever version.
	status, rejected := h.call("POST", "/api/intents/"+intentTwo+"/confirm", session, map[string]any{
		"revision": revTwo, "idempotencyKey": "src-confirm-old",
	})
	if status != 409 {
		t.Fatalf("source-changed confirm should be 409, got %d body=%v", status, rejected)
	}
	errBody := asMap(rejected["error"])
	if errBody["code"] != "SOURCE_CHANGED" {
		t.Fatalf("expected SOURCE_CHANGED, got %v", errBody)
	}
	details := asMap(errBody["details"])
	latest := asMap(details["latestSnapshot"])
	chain := asSlice(latest["sourceChain"])
	if asMap(chain[0])["domain"] != "mirror.resources-example.org" {
		t.Fatalf("conflict must carry the new source chain: %v", latest["sourceChain"])
	}
	if asInt64(details["invalidatedGrants"]) < 1 {
		t.Fatalf("old session grant must be invalidated: %v", details)
	}

	// The old temporary address must have been released.
	status, _, raw := h.getBytes(tempURLTwo, "")
	if status != 410 {
		t.Fatalf("old temp URL should be released (410), got %d body=%s", status, raw)
	}

	// The stored grant bound to fpOne is now invalidated with a reason.
	_, grantsResp := h.call("GET", "/api/grants", session, nil)
	foundInvalid := false
	for _, item := range asSlice(grantsResp["grants"]) {
		grant := asMap(item)
		if grant["fingerprint"] == fpOne && grant["status"] == "invalidated" && grant["invalidReason"] != "" {
			foundInvalid = true
		}
	}
	if !foundInvalid {
		t.Fatalf("old grant must be marked invalidated with reason: %v", grantsResp)
	}

	// Explicit refresh loads the new version; the user then confirms v2.
	status, refreshed := h.call("POST", "/api/intents/"+intentTwo+"/refresh", session, map[string]any{})
	if status != 200 {
		t.Fatalf("refresh failed: %d %v", status, refreshed)
	}
	newRevision := asInt64(refreshed["revision"])
	if newRevision != revTwo+1 {
		t.Fatalf("refresh should bump revision to %d, got %d", revTwo+1, newRevision)
	}
	if refreshed["remembered"] != nil {
		t.Fatal("new attribute tuple must not inherit the old session grant")
	}
	status, confirmedTwo := h.call("POST", "/api/intents/"+intentTwo+"/confirm", session, map[string]any{
		"revision": newRevision, "idempotencyKey": "src-confirm-new",
	})
	if status != 200 {
		t.Fatalf("confirm new version failed: %d %v", status, confirmedTwo)
	}
	_, tasksResp := h.call("GET", "/api/tasks", session, nil)
	if len(asSlice(tasksResp["tasks"])) != 2 {
		t.Fatalf("two distinct confirmed intents should yield two tasks, got %v", tasksResp)
	}
}

func TestEndToEndConcurrentRevisionConflictRequiresExplicitChoice(t *testing.T) {
	h := newHarness(t)
	session := "sess-conflict"
	intentID, revision, fpOne, _, _ := preparePack(t, h, session)

	status, bumped := h.call("POST", "/api/intents/"+intentID+"/concurrent-bump", session, map[string]any{})
	if status != 200 {
		t.Fatalf("concurrent bump failed: %d %v", status, bumped)
	}
	currentRevision := asInt64(bumped["revision"])
	if currentRevision != revision+1 {
		t.Fatalf("bump revision = %d, want %d", currentRevision, revision+1)
	}
	fpTwo := bumped["fingerprint"].(string)
	if fpTwo == fpOne {
		t.Fatal("concurrent version must have a different fingerprint")
	}
	bumpSnapshot := asMap(bumped["snapshot"])
	if asMap(asSlice(bumpSnapshot["sourceChain"])[0])["domain"] != "mirror.resources-example.org" {
		t.Fatalf("concurrent version should carry changed source chain: %v", bumpSnapshot["sourceChain"])
	}

	// The still-open dialog confirms its stale base revision. The server must
	// reject and report both versions rather than silently choosing one.
	status, conflictResp := h.call("POST", "/api/intents/"+intentID+"/confirm", session, map[string]any{
		"revision": revision, "idempotencyKey": "conflict-old",
	})
	if status != 409 {
		t.Fatalf("stale confirm should be 409, got %d %v", status, conflictResp)
	}
	errBody := asMap(conflictResp["error"])
	if errBody["code"] != "VERSION_CONFLICT" {
		t.Fatalf("expected VERSION_CONFLICT, got %v", errBody)
	}
	details := asMap(errBody["details"])
	if details["requiresExplicitChoice"] != true {
		t.Fatalf("conflict must require explicit choice: %v", details)
	}
	if asInt64(details["yourRevision"]) != revision || asInt64(details["currentRevision"]) != currentRevision {
		t.Fatalf("conflict versions wrong: %v", details)
	}
	if details["yourFingerprint"] != fpOne || details["currentFingerprint"] != fpTwo {
		t.Fatal("conflict details must carry both fingerprints")
	}

	_, tasksResp := h.call("GET", "/api/tasks", session, nil)
	if len(asSlice(tasksResp["tasks"])) != 0 {
		t.Fatal("a conflicting confirm must not create a task")
	}

	// Resume after the filter change / conflict: fetch the current version,
	// then explicitly confirm the latest revision.
	status, intentResp := h.call("GET", "/api/intents/"+intentID, session, nil)
	if status != 200 || asInt64(asMap(intentResp["intent"])["revision"]) != currentRevision {
		t.Fatalf("resume should return current revision: %d %v", status, intentResp)
	}
	status, resolved := h.call("POST", "/api/intents/"+intentID+"/confirm", session, map[string]any{
		"revision": currentRevision, "idempotencyKey": "conflict-latest",
	})
	if status != 200 {
		t.Fatalf("explicit latest confirm failed: %d %v", status, resolved)
	}
	if asMap(resolved["task"])["id"] == "" {
		t.Fatalf("explicit resolution should create the task: %v", resolved)
	}
}

func TestEndToEndParallelClicksCreateExactlyOneTask(t *testing.T) {
	h := newHarness(t)
	session := "sess-race"
	intentID, revision, _, _, _ := preparePack(t, h, session)

	const goroutines = 24
	var wg sync.WaitGroup
	statuses := make([]int, goroutines)
	taskIDs := make([]string, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			status, resp, err := h.callRaw("POST", "/api/intents/"+intentID+"/confirm", session, map[string]any{
				"revision":       revision,
				"idempotencyKey": "",
			})
			if err != nil {
				t.Errorf("parallel confirm %d error: %v", i, err)
				return
			}
			statuses[i] = status
			taskIDs[i] = asMap(resp["task"])["id"].(string)
		}(i)
	}
	wg.Wait()

	firstTask := ""
	for i, status := range statuses {
		if status != 200 {
			t.Fatalf("parallel confirm %d status=%d", i, status)
		}
		if firstTask == "" {
			firstTask = taskIDs[i]
		}
		if taskIDs[i] != firstTask {
			t.Fatalf("parallel confirm %d returned task %s, want %s", i, taskIDs[i], firstTask)
		}
	}
	_, tasksResp := h.call("GET", "/api/tasks", session, nil)
	if tasks := asSlice(tasksResp["tasks"]); len(tasks) != 1 {
		t.Fatalf("parallel double clicks must produce exactly one task, got %d: %v", len(tasks), tasksResp)
	}
}
