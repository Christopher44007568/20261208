package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T) (http.Handler, *Manager) {
	t.Helper()
	mgr := NewManager()
	return New(mgr).Routes(), mgr
}

func TestEmptyResultSample(t *testing.T) {
	h, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/empty", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	var tbl map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &tbl); err != nil {
		t.Fatal(err)
	}
	if recs, ok := tbl["records"].([]any); !ok || len(recs) != 0 {
		t.Fatalf("empty sample records wrong: %v", tbl["records"])
	}
	if aggs, ok := tbl["aggregates"].([]any); !ok || len(aggs) != 0 {
		t.Fatalf("empty sample aggregates wrong: %v", tbl["aggregates"])
	}
}

func TestSessionLifecycleAndIsolation(t *testing.T) {
	mgr := NewManager()
	h := New(mgr).Routes()

	a := mgr.GetOrCreate("a")
	b := mgr.GetOrCreate("b")
	_ = b

	// Move in session A through the HTTP API.
	moveBody := map[string]string{"recordId": "r1-2", "newParentId": "r2"}
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/a/move", jsonReader(moveBody))
	req.SetPathValue("id", "a")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("move status = %d body=%s", rr.Code, rr.Body.String())
	}

	viewA := a.View()
	if len(viewA.Records) == 0 {
		t.Fatal("no records in session A")
	}
	storeB := mgr.GetOrCreate("b")
	for _, r := range storeB.View().Records {
		if r.ID == "r1-2" && r.ParentID != "r1" {
			t.Fatalf("session isolation broken: %+v", r)
		}
	}
}

func TestBatchPartialFailureReturns207(t *testing.T) {
	mgr := NewManager()
	h := New(mgr).Routes()
	mgr.GetOrCreate("x")

	body := []map[string]any{
		{"recordId": "r1-1-1", "values": map[string]any{"amount": 25}},
		{"recordId": "r1-1-2", "refs": []string{"ghost"}},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/x/batch", jsonReader(body))
	req.SetPathValue("id", "x")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusMultiStatus {
		t.Fatalf("status = %d, want 207", rr.Code)
	}
	var res map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	failed := res["failed"].([]any)
	if len(failed) != 1 {
		t.Fatalf("want 1 failed item, got %v", failed)
	}
}

func TestCancelReturns409(t *testing.T) {
	mgr := NewManager()
	h := New(mgr).Routes()
	mgr.GetOrCreate("z")

	req := httptest.NewRequest(http.MethodPost, "/api/sessions/z/cancel", bytes.NewReader(nil))
	req.SetPathValue("id", "z")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("cancel status = %d", rr.Code)
	}

	moveBody := map[string]string{"recordId": "r1-1", "newParentId": "r2"}
	req2 := httptest.NewRequest(http.MethodPost, "/api/sessions/z/move", jsonReader(moveBody))
	req2.SetPathValue("id", "z")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusConflict {
		t.Fatalf("move after cancel status = %d, want 409", rr2.Code)
	}
}

func jsonReader(v any) *bytes.Buffer {
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(v)
	return &buf
}
