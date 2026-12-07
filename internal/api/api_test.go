package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"routeconstraint/internal/graph"
	"routeconstraint/internal/store"
)

func testServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	g, err := graph.Sample()
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	srv := New(store.New(g), t.TempDir())
	return srv, srv.Handler()
}

func postJSON(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func get(t *testing.T, h http.Handler, path string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// 端到端：搜索 -> 关闭点触发即时重算 -> 恢复 -> 失败诊断与重复验证。
func TestEndToEndFlow(t *testing.T) {
	_, h := testServer(t)
	query := map[string]any{
		"origin": "WH", "destination": "G", "k": 3,
		"minute": 600, "role": "vip",
	}
	code, body := postJSON(t, h, "/api/search", query)
	if code != http.StatusOK {
		t.Fatalf("search status %d: %v", code, body)
	}
	resp := body["response"].(map[string]any)
	if len(resp["candidates"].([]any)) == 0 {
		t.Fatal("expected candidates")
	}
	if body["cached"].(bool) {
		t.Fatal("first search must not be cached")
	}

	// 关闭 A：版本递增，随后搜索不命中缓存。
	code, mut := postJSON(t, h, "/api/waypoints/A/close", map[string]any{})
	if code != http.StatusOK || mut["version"].(float64) < 1 {
		t.Fatalf("close failed: %d %v", code, mut)
	}
	_, body2 := postJSON(t, h, "/api/search", query)
	if body2["cached"].(bool) {
		t.Fatal("search after close must bypass cache")
	}
	for _, c := range body2["response"].(map[string]any)["candidates"].([]any) {
		for _, n := range c.(map[string]any)["nodes"].([]any) {
			if n == "A" {
				t.Fatal("closed A must not appear in routes")
			}
		}
	}

	// 折叠是视图操作：版本号保持不变。
	versionBefore := body2["version"].(float64)
	code, fold := postJSON(t, h, "/api/waypoints/C/fold", map[string]any{"folded": true})
	if code != http.StatusOK || fold["version"].(float64) != versionBefore {
		t.Fatalf("fold must not bump version: %v", fold)
	}

	// 恢复 A 后再次搜索，缓存再次失效。
	postJSON(t, h, "/api/waypoints/A/restore", map[string]any{})
	_, body3 := postJSON(t, h, "/api/search", query)
	if body3["cached"].(bool) {
		t.Fatal("search after restore must bypass cache")
	}

	// 失败分支诊断与重复验证。
	code, diag := postJSON(t, h, "/api/failures/diagnose", query)
	if code != http.StatusOK {
		t.Fatalf("diagnose failed: %d %v", code, diag)
	}
	cands := diag["candidates"].([]any)
	if len(cands) == 0 {
		t.Fatal("expected failure candidates")
	}
	id := cands[0].(map[string]any)["id"].(string)
	code, v1 := get(t, h, "/api/failures/"+id+"/verify")
	if code != http.StatusOK || !v1["recheckable"].(bool) {
		t.Fatalf("verify failed: %d %v", code, v1)
	}
	_, v2 := get(t, h, "/api/failures/"+id+"/verify")
	if v1["stillFailing"] != v2["stillFailing"] {
		t.Fatal("verification must be repeatable")
	}
}

// 草稿按对象隔离存取。
func TestDraftEndpoints(t *testing.T) {
	_, h := testServer(t)
	draft := map[string]any{
		"search":   map[string]any{"origin": "WH", "destination": "G", "k": 2, "minute": 540, "role": "guest"},
		"selected": 1,
		"note":     "object alpha draft",
	}
	req := httptest.NewRequest(http.MethodPut, "/api/drafts/alpha",
		bytes.NewReader(mustJSON(t, draft)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("put draft: %d %s", rec.Code, rec.Body.String())
	}
	code, got := get(t, h, "/api/drafts/alpha")
	if code != http.StatusOK || got["note"] != "object alpha draft" {
		t.Fatalf("get draft mismatch: %d %v", code, got)
	}
	if code, _ := get(t, h, "/api/drafts/beta"); code != http.StatusNotFound {
		t.Fatalf("beta must have no draft, got %d", code)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
