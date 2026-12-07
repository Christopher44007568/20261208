package store

import "testing"

func TestRetryReusesOriginalPayloadAndIdentity(t *testing.T) {
	st := New()

	first := []byte(`{"data":{"v":1},"failOnce":true}`)
	payload, attempt, shouldFail := st.BeginRequest("req-1", "render", "tpl1", first, true)
	if attempt != 1 || !shouldFail || string(payload) != string(first) {
		t.Fatalf("first attempt wrong: attempt=%d fail=%v", attempt, shouldFail)
	}

	// A retry may carry an altered body; the stored original payload wins.
	retryBody := []byte(`{"data":{"v":999}}`)
	payload, attempt, shouldFail = st.BeginRequest("req-1", "render", "tpl1", retryBody, false)
	if attempt != 2 || shouldFail {
		t.Fatalf("retry attempt wrong: attempt=%d fail=%v", attempt, shouldFail)
	}
	if string(payload) != string(first) {
		t.Fatalf("retry must reuse original payload, got %s", payload)
	}

	rec := st.AppendRecord("req-1", "render", "tpl1", "success", "", 0, 0, "", string(payload))
	if rec.Attempt != 2 || rec.RequestID != "req-1" {
		t.Fatalf("record must keep identity and attempt: %+v", rec)
	}

	// A distinct requestId starts a fresh identity.
	_, attempt, _ = st.BeginRequest("req-2", "render", "tpl1", first, false)
	if attempt != 1 {
		t.Fatalf("new identity should start at attempt 1, got %d", attempt)
	}
}

func TestRecordsAreImmutableAndOrdered(t *testing.T) {
	st := New()
	rec1 := st.AppendRecord("r", "render", "t", "failed", "boom", 0, 0, "", "")
	rec2 := st.AppendRecord("r", "render", "t", "success", "", 0, 0, "", "")

	got, ok := st.GetRecord(rec1.ID)
	if !ok || got.Status != "failed" {
		t.Fatalf("original record mutated or missing: %+v", got)
	}

	list := st.ListRecords(RecordFilter{})
	if len(list) != 2 || list[0].ID != rec2.ID || list[1].ID != rec1.ID {
		t.Fatalf("records should be newest-first and immutable: %+v", list)
	}

	// Mutating the returned copy must not affect stored state.
	list[0].Status = "tampered"
	again, _ := st.GetRecord(rec2.ID)
	if again.Status != "success" {
		t.Fatalf("stored record was mutated through a read copy: %+v", again)
	}
}
