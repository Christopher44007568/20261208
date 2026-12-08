package server_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bilingualsync/internal/model"
	"bilingualsync/internal/server"
	"bilingualsync/internal/store"
	"bilingualsync/internal/sync"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st := store.New()
	// Tests run with cwd = internal/server; the web directory is two levels up.
	webDir := filepath.Join("..", "..", "web")
	assets := os.DirFS(webDir)
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		t.Fatalf("web assets missing at %s: %v", webDir, err)
	}
	h := server.New(st, assets).Routes()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, st
}

func doRequest(t *testing.T, srv *httptest.Server, method, path string, body any, headers map[string]string) (int, map[string]any, string) {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, srv.URL+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw := new(bytes.Buffer)
	_, _ = raw.ReadFrom(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(raw.Bytes(), &parsed)
	return resp.StatusCode, parsed, raw.String()
}

func syncBody() map[string]any {
	return map[string]any{
		"source": map[string]any{
			"app": "playwright-check", "clientId": "client-e2e-001",
			"sessionId": "session-e2e-1", "user": "demo-editor",
			"entry": "web-editor", "trigger": "sync-changed",
		},
		"mode":   "filtered-changes",
		"filter": "changed",
		"chaos":  map[string]any{"enabled": true, "failCids": []string{"C-0002"}, "failOnce": true},
		"lineageOps": []map[string]any{
			{"type": "split", "cid": "C-0002", "from": "C-0002", "into": []string{"C-0002", "C-0007"}, "at": 1700000000000},
		},
		"items": []map[string]any{
			{"cid": "C-0001", "zh": "中文一（已修改）", "en": "English one changed", "rev": 2},
			{"cid": "C-0002", "zh": "中文二", "en": "English two", "rev": 1},
		},
	}
}

func TestDocumentAndStaticAssets(t *testing.T) {
	srv, _ := newTestServer(t)
	status, doc, _ := doRequest(t, srv, "GET", "/api/document", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("document status = %d", status)
	}
	blocks, ok := doc["blocks"].([]any)
	if !ok || len(blocks) != 6 {
		t.Fatalf("seed blocks = %v", doc["blocks"])
	}

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	if resp.StatusCode != 200 || !strings.Contains(string(buf[:n]), "双语内容同步编辑器") {
		t.Fatalf("index status=%d body prefix=%s", resp.StatusCode, buf[:n])
	}

	jsResp, err := http.Get(srv.URL + "/js/engine.js")
	if err != nil {
		t.Fatal(err)
	}
	defer jsResp.Body.Close()
	if jsResp.StatusCode != 200 {
		t.Fatalf("engine.js status = %d", jsResp.StatusCode)
	}
}

func TestSyncProvenanceRunsAndSkip(t *testing.T) {
	srv, st := newTestServer(t)
	headers := map[string]string{
		"X-BSE-App": "header-client", "X-BSE-Client-Id": "header-client-id",
		"X-BSE-Session-Id": "header-session", "X-BSE-User": "header-user", "X-BSE-Entry": "curl",
	}

	status, body, _ := doRequest(t, srv, "POST", "/api/sync", syncBody(), headers)
	if status != http.StatusOK || body["ok"] != true {
		t.Fatalf("sync1 status=%d body=%s", status, body)
	}
	run := body["run"].(map[string]any)
	if run["success"].(float64) != 1 || run["failed"].(float64) != 1 {
		t.Fatalf("run1 counts = %v", map[string]any{"s": run["success"], "f": run["failed"]})
	}
	source := run["source"].(map[string]any)
	if source["clientId"] != "client-e2e-001" || source["trigger"] != "sync-changed" {
		t.Fatalf("run source = %v", source)
	}
	if ops, ok := run["lineageOps"].([]any); !ok || len(ops) != 1 {
		t.Fatalf("lineage ops not persisted on run: %v", run["lineageOps"])
	}

	// Second identical execution: C-0001 skipped via checkpoint; C-0002 retried
	// and succeeds thanks to fail-once.
	status, body2, _ := doRequest(t, srv, "POST", "/api/sync", syncBody(), headers)
	if status != 200 {
		t.Fatalf("sync2 status=%d", status)
	}
	run2 := body2["run"].(map[string]any)
	if run2["skipped"].(float64) != 1 || run2["success"].(float64) != 1 || run2["failed"].(float64) != 0 {
		t.Fatalf("run2 counts = s%v f%v skip%v", run2["success"], run2["failed"], run2["skipped"])
	}
	items := run2["items"].([]any)
	skippedCID := ""
	for _, it := range items {
		rec := it.(map[string]any)
		if rec["status"] == model.StatusSkipped {
			skippedCID = rec["cid"].(string)
			if rec["code"] != sync.CodeAlreadyCompleted {
				t.Fatalf("skip code = %v", rec["code"])
			}
		}
	}
	if skippedCID != "C-0001" {
		t.Fatalf("skipped cid = %q, want C-0001", skippedCID)
	}

	// Request provenance log contains the sync calls with body source.
	status, reqBody, _ := doRequest(t, srv, "GET", "/api/requests", nil, nil)
	if status != 200 {
		t.Fatalf("requests status=%d", status)
	}
	requests := reqBody["requests"].([]any)
	var syncLogs, sourcedLogs int
	for _, r := range requests {
		entry := r.(map[string]any)
		if entry["path"] == "/api/sync" && entry["method"] == "POST" {
			syncLogs++
			src, ok := entry["source"].(map[string]any)
			if ok && src["clientId"] == "client-e2e-001" && entry["runId"] != "" {
				sourcedLogs++
			}
		}
	}
	if syncLogs != 2 || sourcedLogs != 2 {
		t.Fatalf("sync logs=%d sourced=%d (total requests %d)", syncLogs, sourcedLogs, len(requests))
	}

	// Runs endpoint exposes both executions with traceable item records.
	_, runsBody, _ := doRequest(t, srv, "GET", "/api/runs", nil, nil)
	runs := runsBody["runs"].([]any)
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want 2", len(runs))
	}

	// Checkpoints include both CIDs after run2.
	_, cpBody, _ := doRequest(t, srv, "GET", "/api/checkpoints", nil, nil)
	cps := cpBody["checkpoints"].([]any)
	if len(cps) != 2 {
		t.Fatalf("checkpoints = %d, want 2", len(cps))
	}

	// Reset wipes runs/checkpoints/requests; the reset call itself is logged.
	status, resetBody, _ := doRequest(t, srv, "POST", "/api/reset", nil, nil)
	if status != 200 || resetBody["ok"] != true {
		t.Fatalf("reset status=%d body=%v", status, resetBody)
	}
	_, runsAfter, _ := doRequest(t, srv, "GET", "/api/runs", nil, nil)
	if len(runsAfter["runs"].([]any)) != 0 {
		t.Fatal("runs should be empty after reset")
	}
	_, reqAfter, _ := doRequest(t, srv, "GET", "/api/requests", nil, nil)
	reqs := reqAfter["requests"].([]any)
	foundResetLog := false
	for _, r := range reqs {
		entry := r.(map[string]any)
		if entry["path"] == "/api/reset" && entry["status"].(float64) == 200 {
			foundResetLog = true
			if entry["seq"].(float64) != 1 {
				t.Fatalf("reset should restart request sequence at 1, got seq %v", entry["seq"])
			}
		}
	}
	if !foundResetLog {
		t.Fatalf("reset request not logged: %v", reqs)
	}

	if len(st.Runs()) != 0 {
		t.Fatal("store runs not reset")
	}
}

func TestSyncEmptyReturns400(t *testing.T) {
	srv, _ := newTestServer(t)
	status, body, _ := doRequest(t, srv, "POST", "/api/sync", map[string]any{"items": []any{}}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	errBody, ok := body["error"].(map[string]any)
	if !ok || errBody["code"] != "SYNC_ITEMS_EMPTY" {
		t.Fatalf("error body = %v", body)
	}
}

func TestUnknownAPIPath404JSON(t *testing.T) {
	srv, _ := newTestServer(t)
	status, _, raw := doRequest(t, srv, "GET", "/api/nope", nil, nil)
	if status != 404 || !strings.Contains(raw, "NOT_FOUND") {
		t.Fatalf("unknown api status=%d raw=%s", status, raw)
	}
}
