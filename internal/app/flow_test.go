package app

import (
	"encoding/json"
	"testing"
)

const packLink = "link-pack-zip"

func preparePack(t *testing.T, h *harness, session string) (string, int64, string, string, string) {
	t.Helper()
	status, resp := h.call("POST", "/api/intents/prepare", session, map[string]any{"linkId": packLink})
	if status != 200 {
		t.Fatalf("prepare status=%d body=%v", status, resp)
	}
	snapshot := asMap(resp["snapshot"])
	if snapshot["domain"] != "cdn.files-example.com" {
		t.Fatalf("final domain = %v", snapshot["domain"])
	}
	if snapshot["mime"] != "application/zip" || snapshot["fileType"] == "" {
		t.Fatalf("file type missing: %v", snapshot)
	}
	if asInt64(snapshot["sizeBytes"]) != 2_516_582 {
		t.Fatalf("size = %v", snapshot["sizeBytes"])
	}
	if len(asSlice(snapshot["sourceChain"])) != 3 {
		t.Fatalf("source chain hops = %d", len(asSlice(snapshot["sourceChain"])))
	}
	intent := asMap(resp["intent"])
	temp := asMap(resp["temp"])
	return intent["id"].(string), asInt64(intent["revision"]), resp["fingerprint"].(string),
		temp["id"].(string), temp["url"].(string)
}

func TestEndToEndRememberConfirmDedupAndDownload(t *testing.T) {
	h := newHarness(t)
	session := "sess-happy"
	intentID, revision, fp, _, _ := preparePack(t, h, session)

	recorded := false
	for _, record := range h.store.Requests() {
		if record.Source == "confirmer:prepare" && record.LinkID == packLink && record.Status == 200 {
			recorded = true
		}
	}
	if !recorded {
		t.Fatal("mock API must record the confirmer's prepare request source")
	}

	status, confirmed := h.call("POST", "/api/intents/"+intentID+"/confirm", session, map[string]any{
		"revision": revision, "remember": true, "idempotencyKey": "key-1",
	})
	if status != 200 {
		t.Fatalf("confirm status=%d body=%v", status, confirmed)
	}
	task := asMap(confirmed["task"])
	taskID := task["id"].(string)
	if taskID == "" || task["deduped"] == true {
		t.Fatalf("first confirm must create a new task: %v", task)
	}
	grant := asMap(confirmed["grant"])
	if grant["fingerprint"] != fp || grant["status"] != "active" {
		t.Fatalf("session grant must be bound to the snapshot fingerprint: %v", grant)
	}

	for _, key := range []string{"key-1", "key-2"} {
		status, repeat := h.call("POST", "/api/intents/"+intentID+"/confirm", session, map[string]any{
			"revision": revision, "remember": true, "idempotencyKey": key,
		})
		if status != 200 {
			t.Fatalf("repeat confirm status=%d body=%v", status, repeat)
		}
		if asMap(repeat["task"])["id"] != taskID {
			t.Fatalf("repeat click must return the same task %s, got %v", taskID, repeat["task"])
		}
		if asMap(repeat["task"])["deduped"] != true {
			t.Fatal("repeat confirm must be flagged deduped")
		}
	}

	_, tasksResp := h.call("GET", "/api/tasks", session, nil)
	if tasks := asSlice(tasksResp["tasks"]); len(tasks) != 1 {
		t.Fatalf("exactly one download task expected, got %d: %v", len(tasks), tasksResp)
	}

	status, headers, body := h.getBytes("/api/tasks/"+taskID+"/download", session)
	if status != 200 {
		t.Fatalf("download proxy status=%d", status)
	}
	if headers.Get("Content-Type") != "application/zip" {
		t.Fatalf("download content-type = %q", headers.Get("Content-Type"))
	}
	if int64(len(body)) != 2_516_582 {
		t.Fatalf("downloaded bytes = %d", len(body))
	}
	_, taskResp := h.call("GET", "/api/tasks/"+taskID, session, nil)
	if asMap(taskResp["task"])["status"] != "completed" {
		t.Fatalf("task should complete after stream: %v", taskResp)
	}

	// A later click on the same attributes in the same session resolves the
	// remembered, fingerprint-bound grant.
	status, prep2 := h.call("POST", "/api/intents/prepare", session, map[string]any{"linkId": packLink})
	if status != 200 {
		t.Fatalf("second prepare status=%d", status)
	}
	remembered := asMap(prep2["remembered"])
	if remembered == nil || remembered["fingerprint"] != fp {
		t.Fatalf("same attributes should restore session grant: %v", prep2["remembered"])
	}

	// Session isolation: another session has no remembered grant.
	status, prepOther := h.call("POST", "/api/intents/prepare", "sess-other", map[string]any{"linkId": packLink})
	if status != 200 || prepOther["remembered"] != nil {
		t.Fatalf("other session must not inherit the grant: %v", prepOther["remembered"])
	}

	// Cross-session access to a task is rejected.
	status, _ = h.call("GET", "/api/tasks/"+taskID, "sess-other", nil)
	if status != 404 {
		t.Fatalf("cross-session task access should be 404, got %d", status)
	}
}

func TestEndToEndCancelReleasesTempAddress(t *testing.T) {
	h := newHarness(t)
	session := "sess-cancel"
	intentID, _, _, _, tokenURL := preparePack(t, h, session)

	status, _, _ := h.getBytes(tokenURL, "")
	if status != 200 {
		t.Fatalf("temp address should be live before cancel, got %d", status)
	}

	status, cancelResp := h.call("POST", "/api/intents/"+intentID+"/cancel", session,
		map[string]any{"reason": "用户取消"})
	if status != 200 || cancelResp["released"] != true {
		t.Fatalf("cancel should release token: status=%d resp=%v", status, cancelResp)
	}

	status, _, raw := h.getBytes(tokenURL, "")
	if status != 410 {
		t.Fatalf("released temp URL must return 410, got %d", status)
	}
	var envelope map[string]any
	_ = json.Unmarshal(raw, &envelope)
	errBody := asMap(envelope["error"])
	if errBody["code"] != "TEMP_ADDRESS_UNAVAILABLE" {
		t.Fatalf("canceled temp entry must be gone with reason: %s", raw)
	}

	_, tasksResp := h.call("GET", "/api/tasks", session, nil)
	if len(asSlice(tasksResp["tasks"])) != 0 {
		t.Fatal("cancel must not create a download task")
	}
	_, intentResp := h.call("GET", "/api/intents/"+intentID, session, nil)
	if asMap(intentResp["intent"])["state"] != "canceled" {
		t.Fatalf("intent state = %v", intentResp)
	}

	status, again := h.call("POST", "/api/intents/"+intentID+"/cancel", session, map[string]any{})
	if status != 200 || again["alreadyCanceled"] != true {
		t.Fatalf("repeat cancel should be idempotent: status=%d resp=%v", status, again)
	}
}
