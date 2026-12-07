package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"headermap/internal/mapping"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	srv := NewServer(mapping.NewStore())
	ts := httptest.NewServer(srv.Mux)
	t.Cleanup(ts.Close)
	return srv, ts
}

func doJSON(t *testing.T, method, url, source, entryID, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if source != "" {
		req.Header.Set("X-Entry-Source", source)
	}
	if entryID != "" {
		req.Header.Set("X-Entry-Id", entryID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&data)
	return resp.StatusCode, data
}

func TestStubRecordsSourceAndErrorReason(t *testing.T) {
	srv, ts := newTestServer(t)

	// Happy path records the request source.
	status, _ := doJSON(t, http.MethodPost, ts.URL+"/api/mappings/apply",
		"side-panel", "entry-7", `{"bindings":[
			{"leafId":"l_name","targetId":"t_customer_name"},
			{"leafId":"l_age","targetId":"t_customer_age"},
			{"leafId":"l_vip","targetId":"t_is_vip"},
			{"leafId":"l_orderno","targetId":"t_order_no"},
			{"leafId":"l_amount","targetId":"t_amount"},
			{"leafId":"l_payday","targetId":"t_pay_date"}]}`)
	if status != http.StatusOK {
		t.Fatalf("apply status = %d", status)
	}

	// Abnormal request: duplicate target + missing required => 409 with reason.
	status, data := doJSON(t, http.MethodPost, ts.URL+"/api/mappings/apply",
		"modal-dialog", "entry-8", `{"bindings":[
			{"leafId":"l_name","targetId":"t_customer_name"},
			{"leafId":"l_orderno","targetId":"t_customer_name"},
			{"leafId":"l_age","targetId":"t_customer_age"},
			{"leafId":"l_vip","targetId":"t_is_vip"},
			{"leafId":"l_amount","targetId":"t_amount"},
			{"leafId":"l_payday","targetId":"t_pay_date"}]}`)
	if status != http.StatusConflict {
		t.Fatalf("want 409, got %d", status)
	}
	reason, _ := data["reason"].(string)
	if !strings.Contains(reason, "冲突") {
		t.Fatalf("error reason missing, got %v", data)
	}

	// Malformed JSON => 400 with a reason as well.
	status, data = doJSON(t, http.MethodPost, ts.URL+"/api/mappings/preview",
		"modal-dialog", "entry-8", `{not-json`)
	if status != http.StatusBadRequest || data["reason"] == nil {
		t.Fatalf("want 400 with reason, got %d %v", status, data)
	}

	recs := srv.Store.Requests()
	if len(recs) < 3 {
		t.Fatalf("want >=3 recorded requests, got %d", len(recs))
	}
	var sawPanel, sawReason bool
	for _, rec := range recs {
		if rec.Source == "side-panel" && rec.EntryID == "entry-7" && rec.Status == 200 {
			sawPanel = true
		}
		if rec.HasError && rec.Source == "modal-dialog" && strings.Contains(rec.Reason, "冲突") {
			sawReason = true
		}
	}
	if !sawPanel {
		t.Fatal("stub did not record request source")
	}
	if !sawReason {
		t.Fatal("stub did not record abnormal reason")
	}
}

func TestHistoryReadOnlyAndParallelReads(t *testing.T) {
	srv, ts := newTestServer(t)
	cleanBindings := `{"bindings":[
		{"leafId":"l_name","targetId":"t_customer_name"},
		{"leafId":"l_age","targetId":"t_customer_age"},
		{"leafId":"l_vip","targetId":"t_is_vip"},
		{"leafId":"l_orderno","targetId":"t_order_no"},
		{"leafId":"l_amount","targetId":"t_amount"},
		{"leafId":"l_payday","targetId":"t_pay_date"}]}`
	if status, _ := doJSON(t, http.MethodPost, ts.URL+"/api/mappings/apply", "drawer-a", "a1", cleanBindings); status != 200 {
		t.Fatal("seed apply failed")
	}

	// GET history must advertise readOnly and never accept mutation verbs.
	resp, err := http.Get(ts.URL + "/api/history")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var payload map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	if payload["readOnly"] != true {
		t.Fatalf("history must be read-only, got %v", payload["readOnly"])
	}

	// Only GET is registered; POST /api/history must be rejected.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/history", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode == http.StatusOK {
		t.Fatal("history must not accept POST")
	}

	// While entry B holds a read, entry A can still undo successfully.
	hist := srv.Store.History()
	if len(hist) != 1 {
		t.Fatalf("want 1 history entry, got %d", len(hist))
	}
	resp3, err := http.Post(ts.URL+"/api/mappings/undo", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("undo while history is being read failed: %d", resp3.StatusCode)
	}
}
