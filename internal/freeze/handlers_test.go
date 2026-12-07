package freeze

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer() *httptest.Server {
	return httptest.NewServer(NewHandler(NewStore()))
}

func doReq(t *testing.T, method, url, body string) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func mustSession(t *testing.T, base, scene string) string {
	t.Helper()
	code, body := doReq(t, "POST", base+"/api/sessions", `{"scene":"`+scene+`"}`)
	if code != http.StatusCreated || body["status"] != StatusCreated {
		t.Fatalf("create session: code=%d body=%v", code, body)
	}
	return body["session"].(map[string]any)["id"].(string)
}

const recordPayload = `{"source":"update-1",` +
	`"skippedProps":[{"component":"Card","prop":"theme","prev":"a","next":"b","compare":"shallow-equal"}],` +
	`"skippedContexts":[{"component":"Card","context":"Theme","reason":"selector-opt-out"}],` +
	`"cacheBoundaries":[{"component":"List","kind":"memo","hitKey":"k1"}],` +
	`"reasons":[{"kind":"cache-boundary","detail":"memo blocked"}]}`

func TestHandlerFlow(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	sessID := mustSession(t, srv.URL, "dashboard")

	code, body := doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records", recordPayload)
	if code != http.StatusCreated || body["status"] != StatusCreated {
		t.Fatalf("add record: code=%d body=%v", code, body)
	}
	rec := body["record"].(map[string]any)
	recID := rec["id"].(string)
	if rec["status"] != StatusOpen {
		t.Fatalf("new record status: %v", rec["status"])
	}

	// Same source re-entry after page visible again -> one result only.
	code, body = doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records", recordPayload)
	if code != http.StatusOK || body["status"] != StatusDeduplicated {
		t.Fatalf("dedup: code=%d body=%v", code, body)
	}
	if body["record"].(map[string]any)["id"] != recID {
		t.Fatal("dedup must return the original record")
	}

	// Records come back in call order with explicit status.
	doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records", `{"source":"update-2"}`)
	code, body = doReq(t, "GET", srv.URL+"/api/sessions/"+sessID+"/records", "")
	if code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("list: code=%d body=%v", code, body)
	}
	recs := body["records"].([]any)
	if len(recs) != 2 {
		t.Fatalf("want 2 records, got %d", len(recs))
	}
	if recs[0].(map[string]any)["source"] != "update-1" ||
		recs[1].(map[string]any)["source"] != "update-2" {
		t.Fatalf("records out of call order: %v", recs)
	}

	// Recompute subtree only, compare render counts.
	code, body = doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records/"+recID+"/recompute",
		`{"subtreeRoot":"List","before":{"List":4,"Card":12},"after":{"List":1,"Card":3}}`)
	if code != http.StatusOK || body["status"] != StatusRecomputed {
		t.Fatalf("recompute: code=%d body=%v", code, body)
	}

	// Fix a reason; old reason stays in history.
	reasonID := rec["reasons"].([]any)[0].(map[string]any)["id"].(string)
	code, body = doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records/"+recID+"/fix",
		`{"reasonIds":["`+reasonID+`"]}`)
	if code != http.StatusOK || body["status"] != StatusFixed {
		t.Fatalf("fix: code=%d body=%v", code, body)
	}
	fixed := body["record"].(map[string]any)
	if len(fixed["history"].([]any)) != 1 {
		t.Fatalf("history must keep the fixed reason: %v", fixed["history"])
	}
}

func TestHandlerErrors(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()

	code, body := doReq(t, "POST", srv.URL+"/api/sessions", `{"scene":""}`)
	if code != http.StatusBadRequest || body["status"] != "bad_request" {
		t.Fatalf("empty scene: code=%d body=%v", code, body)
	}
	code, body = doReq(t, "POST", srv.URL+"/api/sessions/missing/records", `{"source":"x"}`)
	if code != http.StatusNotFound || body["status"] != "not_found" {
		t.Fatalf("missing session: code=%d body=%v", code, body)
	}
	sessID := mustSession(t, srv.URL, "s")
	code, body = doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records", `{"source":""}`)
	if code != http.StatusBadRequest || body["status"] != "bad_request" {
		t.Fatalf("empty source: code=%d body=%v", code, body)
	}
	code, body = doReq(t, "POST", srv.URL+"/api/sessions/"+sessID+"/records/nope/fix", `{"reasonIds":["r1"]}`)
	if code != http.StatusNotFound || body["status"] != "not_found" {
		t.Fatalf("missing record: code=%d body=%v", code, body)
	}
}
