package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cascadechecker/internal/cascade"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	webFS, err := fs.Sub(os.DirFS("../../web"), ".")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(cascade.DefaultScene(), webFS)
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = strings.NewReader(string(b))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestHealthAndScene(t *testing.T) {
	s := testServer(t)
	code, out := doJSON(t, s.Handler(), http.MethodGet, "/api/health", nil)
	if code != 200 || out["ok"] != true {
		t.Fatalf("health: code=%d out=%v", code, out)
	}
	code, out = doJSON(t, s.Handler(), http.MethodGet, "/api/scene", nil)
	if code != 200 || out["ok"] != true {
		t.Fatalf("scene: code=%d", code)
	}
	report, ok := out["report"].(map[string]any)
	if !ok {
		t.Fatal("missing report")
	}
	if len(report["conflicts"].([]any)) < 5 {
		t.Fatalf("baseline conflicts = %d", len(report["conflicts"].([]any)))
	}
	scene := out["scene"].(map[string]any)
	if scene["domHtml"] == "" {
		t.Fatal("scene domHtml missing")
	}
}

func TestAnalyzeEditAffectedAndCache(t *testing.T) {
	s := testServer(t)
	_, sceneOut := doJSON(t, s.Handler(), http.MethodGet, "/api/scene", nil)
	scene := sceneOut["scene"].(map[string]any)
	css := scene["css"].(string)
	hotfix := "/* @id: hotfix-title-color 线上紧急覆盖：默认标题最终颜色由它决定（layer 轴） */\n#stage .card .card__title {\n  color: #b91c1c;\n}\n"
	if !strings.Contains(css, hotfix) {
		t.Fatal("hotfix block not found in seed css")
	}
	edited := strings.Replace(css, hotfix, "", 1)

	code, out := doJSON(t, s.Handler(), http.MethodPost, "/api/analyze", map[string]any{
		"css": edited, "selectedId": "card-title", "epoch": 2,
	})
	if code != 200 || out["ok"] != true {
		t.Fatalf("analyze: code=%d out=%v", code, out)
	}
	cache := out["cache"].(map[string]any)
	if cache["hit"] != false {
		t.Fatalf("first analyze should miss cache: %v", cache)
	}
	aff := out["affected"].(map[string]any)
	ids := map[string]bool{}
	for _, e := range aff["elements"].([]any) {
		ids[e.(map[string]any)["nodeId"].(string)] = true
	}
	if !ids["card-title"] || !ids["title-free"] {
		t.Fatalf("affected ids = %v", ids)
	}

	// Repeat identical request → cache hit.
	_, out2 := doJSON(t, s.Handler(), http.MethodPost, "/api/analyze", map[string]any{"css": edited})
	if out2["cache"].(map[string]any)["hit"] != true {
		t.Fatal("second identical analyze should hit cache")
	}
}

func TestResetClearsCache(t *testing.T) {
	s := testServer(t)
	doJSON(t, s.Handler(), http.MethodPost, "/api/analyze", map[string]any{"css": "/* x */"})
	code, out := doJSON(t, s.Handler(), http.MethodPost, "/api/reset", map[string]any{})
	if code != 200 {
		t.Fatalf("reset code=%d", code)
	}
	cleared := out["cacheCleared"].(map[string]any)
	if cleared["entries"].(float64) < 1 {
		t.Fatalf("expected cleared entries >=1, got %v", cleared)
	}
	report := out["report"].(map[string]any)
	if len(report["conflicts"].([]any)) != 9 {
		t.Fatalf("reset should restore 9 baseline conflicts, got %d", len(report["conflicts"].([]any)))
	}
	// After reset the cache is empty: next analyze misses again.
	_, out2 := doJSON(t, s.Handler(), http.MethodPost, "/api/analyze", map[string]any{})
	if out2["cache"].(map[string]any)["hit"] != false {
		t.Fatal("cache should have been cleared by reset")
	}
}

func TestDiffEndpointAndBackgroundBoundary(t *testing.T) {
	s := testServer(t)
	_, sceneOut := doJSON(t, s.Handler(), http.MethodGet, "/api/scene", nil)
	scene := sceneOut["scene"].(map[string]any)
	events := scene["backgroundEvents"].([]any)
	bg := events[0].(map[string]any)

	code, out := doJSON(t, s.Handler(), http.MethodPost, "/api/diff", map[string]any{
		"from": map[string]any{"css": scene["css"]},
		"to":   map[string]any{"css": scene["css"], "background": bg},
	})
	if code != 200 || out["ok"] != true {
		t.Fatalf("diff code=%d out=%v", code, out)
	}
	boundary := out["boundary"].(map[string]any)
	if boundary == nil || boundary["rootRuleIds"] == nil {
		t.Fatalf("boundary missing: %v", out)
	}
	roots := boundary["rootRuleIds"].([]any)
	if len(roots) != 1 || roots[0] != "bg-hero-v2" {
		t.Fatalf("roots = %v", roots)
	}
}

func TestStaticIndexServed(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "CSS 层叠冲突检查器") {
		t.Fatalf("index status=%d body prefix=%s", rec.Code, rec.Body.String()[:min(120, len(rec.Body.String()))])
	}
	req2 := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	rec2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != 200 || !strings.Contains(rec2.Body.String(), "runAnalysis") {
		t.Fatalf("app.js status=%d", rec2.Code)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
