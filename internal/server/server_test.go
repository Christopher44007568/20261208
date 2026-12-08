package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"refgraph-editor/internal/server"
)

func newTestServer(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()
	srv := server.New()
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, ts.Client()
}

func postJSON(t *testing.T, client *http.Client, url string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	var data map[string]any
	_ = json.Unmarshal(payload, &data)
	return resp.StatusCode, data
}

func getJSON(t *testing.T, client *http.Client, url string) (int, map[string]any) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	var data map[string]any
	_ = json.Unmarshal(payload, &data)
	return resp.StatusCode, data
}

func TestEmbeddedAssetsServed(t *testing.T) {
	ts, client := newTestServer(t)
	for _, path := range []string{"/", "/app.js", "/graph-view.js", "/sync.js", "/styles.css"} {
		resp, err := client.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d", path, resp.StatusCode)
		}
		if path == "/" && !strings.Contains(string(body), "文档引用图编辑器") {
			t.Fatal("index.html missing title")
		}
		if path == "/app.js" && !strings.Contains(string(body), "adoptState") {
			t.Fatal("app.js not served")
		}
	}
}

func TestStateSeedHealth(t *testing.T) {
	ts, client := newTestServer(t)
	status, data := getJSON(t, client, ts.URL+"/api/state")
	if status != 200 {
		t.Fatalf("state status = %d", status)
	}
	if data["version"].(float64) != 1 {
		t.Fatalf("version = %v", data["version"])
	}
	h := data["health"].(map[string]any)
	if h["validCount"].(float64) != 4 || h["circularCount"].(float64) != 4 || h["danglingCount"].(float64) != 1 {
		t.Fatalf("health = %+v", h)
	}
}

func TestRenameUndoHTTPFlow(t *testing.T) {
	ts, client := newTestServer(t)

	status, data := postJSON(t, client, ts.URL+"/api/rename", map[string]string{
		"bizNo": "CH-002", "newName": "登录与身份验证",
	})
	if status != 200 {
		t.Fatalf("rename status = %d body=%v", status, data)
	}
	result := data["result"].(map[string]any)
	updated := result["updated"].([]any)
	if len(updated) != 1 {
		t.Fatalf("updated = %+v", updated)
	}
	change := updated[0].(map[string]any)
	if change["referenceId"] != "R-1001" || change["newText"] != "登录与身份验证" {
		t.Fatalf("change = %+v", change)
	}
	state := data["state"].(map[string]any)
	refs := state["references"].([]any)
	var r1001 map[string]any
	for _, r := range refs {
		rm := r.(map[string]any)
		if rm["id"] == "R-1001" {
			r1001 = rm
		}
	}
	if r1001["text"] != "登录与身份验证" {
		t.Fatalf("R-1001 text = %v", r1001["text"])
	}

	status, data = postJSON(t, client, ts.URL+"/api/undo", map[string]any{})
	if status != 200 {
		t.Fatalf("undo status = %d body=%v", status, data)
	}
	state = data["state"].(map[string]any)
	for _, r := range state["references"].([]any) {
		rm := r.(map[string]any)
		if rm["id"] == "R-1001" && rm["text"] != "登录与认证" {
			t.Fatalf("undo did not restore R-1001: %+v", rm)
		}
	}
}

func TestRenameErrorsCarryReasonsAndStatus(t *testing.T) {
	ts, client := newTestServer(t)

	status, data := postJSON(t, client, ts.URL+"/api/rename", map[string]string{
		"bizNo": "CH-002", "newName": "   ",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("empty rename status = %d", status)
	}
	if !strings.Contains(data["error"].(string), "不能为空") || data["code"] != "invalid_input" {
		t.Fatalf("error payload = %+v", data)
	}

	status, data = postJSON(t, client, ts.URL+"/api/rename", map[string]string{
		"bizNo": "CH-999", "newName": "X",
	})
	if status != http.StatusNotFound {
		t.Fatalf("missing biz status = %d", status)
	}
	if !strings.Contains(data["error"].(string), "CH-999") || data["code"] != "not_found" {
		t.Fatalf("missing biz payload = %+v", data)
	}

	// Failed rename must not bump the served version.
	_, state := getJSON(t, client, ts.URL+"/api/state")
	if state["version"].(float64) != 1 {
		t.Fatalf("version after failures = %v, want 1", state["version"])
	}
}

func TestDependenciesAndDeleteHTTPFlow(t *testing.T) {
	ts, client := newTestServer(t)
	status, data := getJSON(t, client, ts.URL+"/api/dependencies?bizNo=ATT-001")
	if status != 200 || data["count"].(float64) != 1 {
		t.Fatalf("dependencies status=%d data=%+v", status, data)
	}
	deps := data["dependencies"].([]any)
	dep := deps[0].(map[string]any)
	ref := dep["reference"].(map[string]any)
	if ref["id"] != "R-1006" || dep["sourceName"] != "数据导出" {
		t.Fatalf("dependency = %+v", dep)
	}

	status, data = postJSON(t, client, ts.URL+"/api/delete", map[string]string{"bizNo": "ATT-001"})
	if status != 200 {
		t.Fatalf("delete status=%d data=%+v", status, data)
	}
	result := data["result"].(map[string]any)
	danglingIDs := result["danglingReferenceIds"].([]any)
	if len(danglingIDs) != 1 || danglingIDs[0] != "R-1006" {
		t.Fatalf("dangling ids = %+v", danglingIDs)
	}
	state := data["state"].(map[string]any)
	h := state["health"].(map[string]any)
	if h["danglingCount"].(float64) != 2 {
		t.Fatalf("after delete dangling = %v", h["danglingCount"])
	}

	status, data = postJSON(t, client, ts.URL+"/api/undo", map[string]any{})
	if status != 200 {
		t.Fatalf("undo delete status=%d", status)
	}
	state = data["state"].(map[string]any)
	h = state["health"].(map[string]any)
	if h["danglingCount"].(float64) != 1 {
		t.Fatalf("undo delete dangling = %v", h["danglingCount"])
	}
}

func TestAddReferenceHTTPAndValidation(t *testing.T) {
	ts, client := newTestServer(t)
	status, data := postJSON(t, client, ts.URL+"/api/references", map[string]string{
		"sourceBizNo": "CH-003", "targetBizNo": "TERM-001",
	})
	if status != 200 {
		t.Fatalf("add status=%d data=%+v", status, data)
	}
	result := data["result"].(map[string]any)
	ref := result["reference"].(map[string]any)
	if ref["id"] != "R-1010" || ref["text"] != "访问令牌" || ref["status"] != "valid" {
		t.Fatalf("new ref = %+v", ref)
	}
	dir := result["direction"].(map[string]any)
	if !strings.Contains(dir["label"].(string), "→") {
		t.Fatalf("direction = %+v", dir)
	}

	status, data = postJSON(t, client, ts.URL+"/api/references", map[string]string{
		"sourceBizNo": "CH-001", "targetBizNo": "NOPE",
	})
	if status != http.StatusNotFound || data["code"] != "not_found" {
		t.Fatalf("bad add status=%d data=%+v", status, data)
	}
}

func TestResetHTTP(t *testing.T) {
	ts, client := newTestServer(t)
	if status, data := postJSON(t, client, ts.URL+"/api/rename", map[string]string{
		"bizNo": "CH-001", "newName": "临时",
	}); status != 200 {
		t.Fatalf("pre-reset rename status=%d data=%+v", status, data)
	}
	status, data := postJSON(t, client, ts.URL+"/api/reset", map[string]any{})
	if status != 200 {
		t.Fatalf("reset status=%d", status)
	}
	state := data["state"].(map[string]any)
	if state["version"].(float64) != 1 || state["canUndo"].(bool) {
		t.Fatalf("reset state = %+v", state)
	}
}
