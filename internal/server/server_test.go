package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cspreplay/internal/replay"
	"cspreplay/internal/store"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-csp-reports.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "store.json"), seed, store.SeedPolicyText)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	eng := replay.NewEngine(st)
	srv := New(st, eng, nil, seed, store.SeedPolicyText)
	if err := srv.EnsureBaseline(context.Background()); err != nil {
		t.Fatalf("ensure baseline: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any, http.Header) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, resp.Header
}

func TestHealthAndVersionedTestEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	code, health, _ := doJSON(t, "GET", ts.URL+"/api/health", nil)
	if code != 200 || health["ok"] != true {
		t.Fatalf("health wrong: %d %v", code, health)
	}
	code, ver, hdr := doJSON(t, "GET", ts.URL+"/api/test/version", nil)
	if code != 200 || ver["version"] != TestEndpointVersion {
		t.Fatalf("version endpoint wrong: %d %v", code, ver)
	}
	if hdr.Get("X-CSP-Test-Version") != TestEndpointVersion {
		t.Fatalf("missing version header: %v", hdr)
	}
	code, cmp, _ := doJSON(t, "GET", ts.URL+"/api/test/version/compare?a=test-endpoint-v1&b=test-endpoint-v3", nil)
	if code != 200 || cmp["relation"] != "older" || cmp["compare"].(float64) != -1 {
		t.Fatalf("compare wrong: %d %v", code, cmp)
	}
	code, blocked, _ := doJSON(t, "GET", ts.URL+"/api/test/probe?resource=https://evil.example.com/x.js", nil)
	if code != 403 {
		t.Fatalf("external probe must be forbidden, got %d %v", code, blocked)
	}
	code, probe, ph := doJSON(t, "GET", ts.URL+"/api/test/probe?resource=fixture/app.js", nil)
	if code != 200 || probe["version"] != TestEndpointVersion || ph.Get("X-CSP-Test-Version") == "" {
		t.Fatalf("local probe wrong: %d %v %v", code, probe, ph)
	}
}

func TestStateImportAndDedupe(t *testing.T) {
	_, ts := newTestServer(t)
	code, state, _ := doJSON(t, "GET", ts.URL+"/api/state", nil)
	if code != 200 {
		t.Fatalf("state status %d", code)
	}
	data := state["data"].(map[string]any)
	events := data["events"].([]any)
	if len(events) != 16 {
		t.Fatalf("seed events=%d want 16", len(events))
	}
	groups := state["groups"].(map[string]any)
	if len(groups["page"].([]any)) != 8 || len(groups["directive"].([]any)) != 7 {
		t.Fatalf("group counts wrong: %v", groups)
	}

	jsonl := "{\"document-uri\":\"https://new.example.com/p\",\"blocked-uri\":\"https://new-cdn.example.com/x.js\",\"effective-directive\":\"script-src\"}\n"
	code, imp, _ := doJSON(t, "POST", ts.URL+"/api/import", map[string]any{"content": jsonl, "sourceName": "unit.jsonl"})
	if code != 200 || int(imp["addedCount"].(float64)) != 1 {
		t.Fatalf("import jsonl wrong: %d %v", code, imp)
	}
	code, imp2, _ := doJSON(t, "POST", ts.URL+"/api/import", map[string]any{"content": jsonl})
	if code != 200 || int(imp2["addedCount"].(float64)) != 0 || int(imp2["skippedCount"].(float64)) != 1 {
		t.Fatalf("duplicate import must skip: %d %v", code, imp2)
	}
	code, bad, _ := doJSON(t, "POST", ts.URL+"/api/import", map[string]any{"content": "not json"})
	if code != 400 || !strings.Contains(bad["error"].(string), "无法识别") {
		t.Fatalf("bad import should 400: %d %v", code, bad)
	}
}

func TestRawPayloadImport(t *testing.T) {
	_, ts := newTestServer(t)
	raw := `[{"csp-report":{"document-uri":"https://raw.example.com/p","blocked-uri":"https://raw-cdn.example.com/a.js","effective-directive":"script-src"}}]`
	req, err := http.NewRequest("POST", ts.URL+"/api/import?sourceName=raw-array.json", strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode != 200 || int(body["addedCount"].(float64)) != 1 {
		t.Fatalf("raw array import wrong: status=%d body=%v", resp.StatusCode, body)
	}
}

func TestPolicyUpdateAndReplayAPI(t *testing.T) {
	_, ts := newTestServer(t)
	code, bad, _ := doJSON(t, "POST", ts.URL+"/api/policy", map[string]any{"text": "garbage directive !! "})
	if code != 400 {
		t.Fatalf("invalid policy should 400, got %d %v", code, bad)
	}
	code, st, _ := doJSON(t, "GET", ts.URL+"/api/state", nil)
	v1 := st["data"].(map[string]any)["policies"].([]any)[0].(map[string]any)["text"].(string)
	v2 := strings.Replace(v1,
		"script-src 'self' https://cdn.example.net https://js.example.com",
		"script-src 'self' https://cdn.example.net https://js.example.com https://tracker.example.org", 1)
	code, upd, _ := doJSON(t, "POST", ts.URL+"/api/policy", map[string]any{"text": v2, "note": "t"})
	if code != 200 {
		t.Fatalf("policy update %d %v", code, upd)
	}
	if int(upd["affectedCount"].(float64)) != 4 {
		t.Fatalf("affectedCount=%v want 4", upd["affectedCount"])
	}
	plan := upd["replayRequest"].(map[string]any)
	code, run, _ := doJSON(t, "POST", ts.URL+"/api/replay", plan)
	if code != 200 || run["status"] != "completed" {
		t.Fatalf("sync replay wrong: %d %v", code, run)
	}
	if len(run["results"].([]any)) != 4 || run["policyId"] != "policy-v2" {
		t.Fatalf("replay scope/policy wrong: %v", run)
	}
	code, runs, _ := doJSON(t, "GET", ts.URL+"/api/runs", nil)
	if code != 200 || len(runs["runs"].([]any)) != 2 {
		t.Fatalf("runs history wrong: %d %v", code, runs)
	}
}

func TestAsyncJobCancel(t *testing.T) {
	_, ts := newTestServer(t)
	code, start, _ := doJSON(t, "POST", ts.URL+"/api/replay/runs",
		map[string]any{"scope": map[string]any{"kind": "all"}, "stepDelayMs": 200})
	if code != 202 {
		t.Fatalf("start job status %d %v", code, start)
	}
	rid := start["runId"].(string)
	time.Sleep(250 * time.Millisecond)
	code, _, _ = doJSON(t, "POST", ts.URL+"/api/replay/runs/"+rid+"/cancel", nil)
	if code != 200 {
		t.Fatalf("cancel status %d", code)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		code, job, _ := doJSON(t, "GET", ts.URL+"/api/replay/runs/"+rid, nil)
		if code == 200 {
			switch job["status"] {
			case "canceled", "completed", "failed":
				if job["status"] != "canceled" {
					t.Fatalf("expected canceled job, got %s", job["status"])
				}
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("job did not reach canceled terminal state")
}
