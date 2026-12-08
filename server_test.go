package dqrulebench

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	store, err := OpenStore("")
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(NewBench(store))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func doJSON(t *testing.T, ts *httptest.Server, method, path string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp.StatusCode, decoded, raw
}

func errorCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestHTTPHealthAndConsole(t *testing.T) {
	_, ts := newTestServer(t)
	status, body, _ := doJSON(t, ts, "GET", "/api/health", nil)
	if status != 200 || body["service"] != ServiceName || body["status"] != "ok" {
		t.Fatalf("health bad: %d %v", status, body)
	}
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	html, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(html), "数据质量规则演练台") {
		t.Fatalf("console index not served: status=%d", resp.StatusCode)
	}
	respJS, err := http.Get(ts.URL + "/app.js")
	if err != nil {
		t.Fatal(err)
	}
	defer respJS.Body.Close()
	js, _ := io.ReadAll(respJS.Body)
	if respJS.StatusCode != 200 || !strings.Contains(string(js), "/api/rehearsals") {
		t.Fatalf("app.js not served correctly: %d", respJS.StatusCode)
	}
}

func TestHTTPCycleReturns409WithPath(t *testing.T) {
	_, ts := newTestServer(t)
	doJSON(t, ts, "POST", "/api/rules", Rule{ID: "rc_a", Name: "A", Enabled: true, Operator: OpDependency, DependsOn: []string{"rc_b"}})
	doJSON(t, ts, "POST", "/api/rules", Rule{ID: "rc_b", Name: "B", Enabled: true, Operator: OpDependency, DependsOn: []string{"rc_a"}})
	status, body, _ := doJSON(t, ts, "POST", "/api/rehearsals", map[string]any{})
	if status != http.StatusConflict || errorCode(body) != CodeCycleBlocked {
		t.Fatalf("want 409 cycle_blocked, got %d %v", status, body)
	}
	errBody := body["error"].(map[string]any)
	details, _ := errBody["details"].(map[string]any)
	cycle, _ := details["cycle"].([]any)
	if len(cycle) != 3 || cycle[0] != "rc_a" || cycle[2] != "rc_a" {
		t.Fatalf("cycle details wrong: %v", details)
	}
}

func TestHTTPSeedRehearseAndIncrementalDisable(t *testing.T) {
	_, ts := newTestServer(t)
	status, seed, _ := doJSON(t, ts, "POST", "/api/seed/demo", nil)
	if status != 200 || seed["rulesAdded"] != float64(7) || seed["samplesAdded"] != float64(14) {
		t.Fatalf("seed bad: %d %v", status, seed)
	}
	status, runBody, _ := doJSON(t, ts, "POST", "/api/rehearsals", map[string]any{})
	if status != 200 {
		t.Fatalf("rehearse status=%d body=%v", status, runBody)
	}
	reh, _ := runBody["rehearsal"].(map[string]any)
	cells, _ := reh["cells"].([]any)
	if len(cells) != 98 {
		t.Fatalf("want 98 cells (7 rules x 14 samples), got %d", len(cells))
	}
	run, _ := reh["run"].(map[string]any)
	if run["status"] != RunDone || run["id"] == "" {
		t.Fatalf("run not done: %v", run)
	}

	status, toggle, _ := doJSON(t, ts, "POST", "/api/rules/r_phone_bad/enabled", map[string]any{"enabled": false})
	if status != 200 {
		t.Fatalf("toggle status=%d body=%v", status, toggle)
	}
	rc, _ := toggle["recompute"].(map[string]any)
	if rc["recomputedCells"] != float64(28) || rc["preservedCells"] != float64(70) {
		t.Fatalf("incremental counts wrong: %v", rc)
	}
	affected, _ := rc["affected"].([]any)
	if len(affected) != 2 || affected[0] != "r_phone_bad" || affected[1] != "r_phone_escalate" {
		t.Fatalf("affected wrong: %v", affected)
	}
}

func TestHTTPDeleteObjectBlocksConfirm(t *testing.T) {
	_, ts := newTestServer(t)
	doJSON(t, ts, "POST", "/api/rules", Rule{ID: "r_empty", Enabled: true, Operator: OpEmpty, Field: "name"})
	status, _, _ := doJSON(t, ts, "POST", "/api/samples", Sample{
		ID: "s-http", Object: DataObject{ID: "obj-http-1", Fields: map[string]any{}},
	})
	if status != 201 {
		t.Fatalf("create sample status=%d", status)
	}
	status, runBody, _ := doJSON(t, ts, "POST", "/api/rehearsals", map[string]any{})
	if status != 200 {
		t.Fatalf("rehearse %d", status)
	}
	reh := runBody["rehearsal"].(map[string]any)
	pending, _ := reh["pending"].([]any)
	if len(pending) != 1 {
		t.Fatalf("want 1 pending, got %d", len(pending))
	}
	rv := pending[0].(map[string]any)
	rvID := rv["id"].(string)

	status, delBody, _ := doJSON(t, ts, "DELETE", "/api/objects/obj-http-1", nil)
	if status != 200 {
		t.Fatalf("delete object status=%d body=%v", status, delBody)
	}
	inv, _ := delBody["invalidatedReviews"].([]any)
	if len(inv) != 1 || inv[0] != rvID {
		t.Fatalf("invalidated reviews wrong: %v", inv)
	}
	status, confirmBody, _ := doJSON(t, ts, "POST", "/api/reviews/"+rvID+"/confirm", map[string]any{})
	if status != 409 || errorCode(confirmBody) != CodeSourceObjectDeleted {
		t.Fatalf("confirm after delete want 409 source_object_deleted, got %d %v", status, confirmBody)
	}
	status, completedBody, _ := doJSON(t, ts, "GET", "/api/reviews?status=confirmed", nil)
	if status != 200 {
		t.Fatalf("list completed status=%d", status)
	}
	reviews, _ := completedBody["reviews"].([]any)
	if len(reviews) != 0 {
		t.Fatalf("completed list must be empty, got %v", reviews)
	}
}

func TestHTTPCheckpointFence(t *testing.T) {
	_, ts := newTestServer(t)
	doJSON(t, ts, "POST", "/api/rules", Rule{ID: "r_eq", Enabled: true, Operator: OpEq, Field: "status", Params: map[string]any{"value": "blocked"}})
	doJSON(t, ts, "POST", "/api/samples", Sample{ID: "s-cp", Object: DataObject{ID: "o-cp", Fields: map[string]any{"status": "active"}}})
	_, runBody, _ := doJSON(t, ts, "POST", "/api/rehearsals", map[string]any{})
	t1 := runBody["rehearsal"].(map[string]any)["run"].(map[string]any)
	oldID := t1["id"].(string)

	_, cpBody, _ := doJSON(t, ts, "POST", "/api/checkpoints", map[string]any{"name": "cp-http"})
	cpID := cpBody["checkpoint"].(map[string]any)["id"].(string)
	status, restoreBody, _ := doJSON(t, ts, "POST", "/api/checkpoints/"+cpID+"/restore", map[string]any{})
	if status != 200 {
		t.Fatalf("restore status=%d %v", status, restoreBody)
	}
	restore := restoreBody["restore"].(map[string]any)
	if restore["gen"] != float64(1) {
		t.Fatalf("restore gen wrong: %v", restore["gen"])
	}

	status, getBody, _ := doJSON(t, ts, "GET", "/api/runs/"+oldID, nil)
	if status != 200 || getBody["run"].(map[string]any)["status"] != RunStale {
		t.Fatalf("old run should be stale: %d %v", status, getBody)
	}
	status, staleBody, _ := doJSON(t, ts, "POST", "/api/rehearsals", map[string]any{"runId": oldID})
	if status != 409 || errorCode(staleBody) != CodeStaleTaskIdentity {
		t.Fatalf("stale identity reuse want 409 stale_task_identity, got %d %v", status, staleBody)
	}
	status, newRunBody, _ := doJSON(t, ts, "POST", "/api/rehearsals", map[string]any{})
	if status != 200 {
		t.Fatalf("fresh rehearse status=%d", status)
	}
	newRun := newRunBody["rehearsal"].(map[string]any)["run"].(map[string]any)
	if newRun["gen"] != float64(1) || newRun["id"] == oldID {
		t.Fatalf("new run identity wrong: %v", newRun)
	}
}

func TestHTTPBoundaryReportAndExpectedEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	status, report, raw := doJSON(t, ts, "GET", "/api/boundary", nil)
	if status != 200 {
		t.Fatalf("boundary status=%d", status)
	}
	if report["status"] != "ok" || report["total"] != float64(25) || report["passed"] != float64(25) {
		t.Fatalf("boundary report not fully passing: %v", report)
	}
	if !strings.Contains(string(raw), "cycle_blocked") {
		t.Fatal("boundary report missing scenario detail")
	}

	doJSON(t, ts, "POST", "/api/rules", Rule{ID: "r1", Enabled: true, Operator: OpEmpty, Field: "name"})
	doJSON(t, ts, "POST", "/api/samples", Sample{ID: "s1", Object: DataObject{ID: "o1", Fields: map[string]any{"name": "x"}}})
	want := true
	status, body, _ := doJSON(t, ts, "PUT", "/api/samples/s1/expected", map[string]any{"ruleId": "r1", "expectedHit": want})
	if status != 200 {
		t.Fatalf("set expected status=%d %v", status, body)
	}
	sample := body["sample"].(map[string]any)
	expected := sample["expected"].(map[string]any)
	if expected["r1"] != true {
		t.Fatalf("expected not persisted: %v", expected)
	}
}
