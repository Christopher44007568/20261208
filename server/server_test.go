package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"fielddiff/review"
)

func newTestServer(t *testing.T) (*Server, *review.Store) {
	t.Helper()
	store := review.NewStore()
	store.AddSource(review.Source{Name: "v1", Records: map[string]review.Record{
		"u1": {PK: "u1", Fields: map[string]review.Value{"age": "30"}},
	}})
	store.AddSource(review.Source{Name: "v2", Records: map[string]review.Record{
		"u1": {PK: "u1", Fields: map[string]review.Value{"age": "31"}},
	}})
	return New(store), store
}

func do(t *testing.T, srv *Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestDecideThenFailureReceiptStaysFailed(t *testing.T) {
	srv, store := newTestServer(t)

	code, body := do(t, srv, "POST", "/api/decisions", map[string]any{
		"pk": "u1", "field": "age", "source": "v2", "baseRevision": store.Revision(),
	})
	if code != http.StatusOK {
		t.Fatalf("decide failed: %d %v", code, body)
	}
	opID := body["decision"].(map[string]any)["OpID"].(string)

	code, body = do(t, srv, "POST", "/api/receipts", map[string]any{
		"Epoch": store.Epoch(), "OpID": opID, "Success": false,
	})
	if code != http.StatusOK {
		t.Fatalf("receipt failed: %d %v", code, body)
	}
	if got := body["decision"].(map[string]any)["State"]; got != "failed" {
		t.Fatalf("failure receipt must not display success, got %v", got)
	}
}

func TestStaleEpochReceiptRejectedOverHTTP(t *testing.T) {
	srv, store := newTestServer(t)

	_, body := do(t, srv, "POST", "/api/decisions", map[string]any{
		"pk": "u1", "field": "age", "source": "v2", "baseRevision": store.Revision(),
	})
	opID := body["decision"].(map[string]any)["OpID"].(string)
	oldEpoch := store.Epoch()

	do(t, srv, "POST", "/api/session/restore", nil)

	code, body := do(t, srv, "POST", "/api/receipts", map[string]any{
		"Epoch": oldEpoch, "OpID": opID, "Success": true,
	})
	if code != http.StatusConflict || body["code"] != "stale_epoch" {
		t.Fatalf("stale callback must be rejected, got %d %v", code, body)
	}
}

func TestConcurrentDecideGetsConflict(t *testing.T) {
	srv, store := newTestServer(t)
	base := store.Revision()

	payload := map[string]any{"pk": "u1", "field": "age", "source": "v1", "baseRevision": base}
	if code, _ := do(t, srv, "POST", "/api/decisions", payload); code != http.StatusOK {
		t.Fatal("first decide should succeed")
	}
	// Same field, different source, stale base: a real concurrent edit.
	code, body := do(t, srv, "POST", "/api/decisions", map[string]any{
		"pk": "u1", "field": "age", "source": "v2", "baseRevision": base,
	})
	if code != http.StatusConflict || body["code"] != "stale_revision" {
		t.Fatalf("concurrent edit must conflict, got %d %v", code, body)
	}
}

func TestRetriedDecideReturnsSameOp(t *testing.T) {
	srv, store := newTestServer(t)
	payload := map[string]any{"pk": "u1", "field": "age", "source": "v2", "baseRevision": store.Revision()}

	_, first := do(t, srv, "POST", "/api/decisions", payload)
	_, second := do(t, srv, "POST", "/api/decisions", payload)
	op1 := first["decision"].(map[string]any)["OpID"]
	op2 := second["decision"].(map[string]any)["OpID"]
	if op1 != op2 {
		t.Fatalf("retried decide must reuse op, got %v vs %v", op1, op2)
	}
}

func TestMergeEndpointReportsUnresolvedConflict(t *testing.T) {
	srv, _ := newTestServer(t)
	code, body := do(t, srv, "POST", "/api/merge", nil)
	if code != http.StatusConflict || body["code"] != "unresolved_conflict" {
		t.Fatalf("expected unresolved_conflict, got %d %v", code, body)
	}
	if got := fmt.Sprint(body["error"]); got == "" {
		t.Fatal("error message should explain the unresolved conflict")
	}
}
