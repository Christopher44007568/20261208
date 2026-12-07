package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

type server struct {
	engine    *Engine
	scenarios *ScenarioManager
	results   *ResultStore

	mu    sync.Mutex
	undos map[string]*snapshot
	seq   int
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return false
	}
	return true
}

func main() {
	root := filepath.Join("data")
	store := NewStore(root)
	srv := &server{
		engine:    NewEngine(store),
		scenarios: NewScenarioManager(),
		results:   NewResultStore(filepath.Join(root, "results.json")),
		undos:     map[string]*snapshot{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/scenarios", srv.handleScenarios)
	mux.HandleFunc("POST /api/scenario", srv.handleScenarioSet)
	mux.HandleFunc("POST /api/rename/preview", srv.handlePreview)
	mux.HandleFunc("POST /api/rename/apply", srv.handleApply)
	mux.HandleFunc("POST /api/rename/undo", srv.handleUndo)
	mux.HandleFunc("GET /api/results", srv.handleResults)
	mux.HandleFunc("POST /api/fixtures/reset", srv.handleReset)
	mux.Handle("/", http.FileServer(http.Dir("web")))

	addr := ":" + envOr("PORT", "8090")
	log.Printf("翻译资源键重命名工作台已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (s *server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"active":    s.scenarios.Active(),
		"scenarios": s.scenarios.List(),
	})
}

func (s *server) handleScenarioSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !s.scenarios.Set(body.ID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未知场景: " + body.ID})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"active": s.scenarios.Active()})
}

// resolvePairs returns the request pairs, or the deterministic mock batch when
// the caller asks for mock mode (used for local联调重复返回同一测试响应).
func (s *server) resolvePairs(req *RenameRequest, mock bool) {
	if mock || len(req.Pairs) == 0 {
		req.Pairs = mockPairs(s.scenarios.Active())
	}
	if req.Object == "" {
		req.Object = "checkout"
	}
}

func (s *server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req RenameRequest
	if !decode(w, r, &req) {
		return
	}
	s.resolvePairs(&req, r.URL.Query().Get("mock") == "1")
	resp, err := s.engine.Preview(req)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RenameRequest
		Confirmed []string `json:"confirmed"`
		Mock      bool     `json:"mock"`
	}
	if !decode(w, r, &body) {
		return
	}
	req := body.RenameRequest
	s.resolvePairs(&req, body.Mock)

	// partial-failure 场景：模拟写入第 2 个文件时失败。
	if s.scenarios.Active() == "partial-failure" {
		failAfterFiles = 1
		defer func() { failAfterFiles = -1 }()
	}

	resp, snap, err := s.engine.Apply(req, body.Confirmed)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if resp.Applied && snap != nil {
		s.mu.Lock()
		s.seq++
		resp.UndoToken = fmt.Sprintf("undo-%d", s.seq)
		s.undos[resp.UndoToken] = snap
		s.mu.Unlock()
	}
	s.results.Add(req.Object, req.Filter, SavedResult{
		Action: "apply", Applied: resp.Applied, RolledBack: resp.RolledBack,
		Updated: resp.Updated, Failed: resp.Failed, Message: resp.Message,
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleUndo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token  string `json:"token"`
		Object string `json:"object"`
		Filter string `json:"filter"`
	}
	if !decode(w, r, &body) {
		return
	}
	s.mu.Lock()
	snap, ok := s.undos[body.Token]
	if ok {
		delete(s.undos, body.Token)
	}
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, UndoResponse{Restored: false, Message: "撤销令牌不存在或已使用"})
		return
	}
	restored := s.engine.restore(snap)
	resp := UndoResponse{
		Restored: true,
		Files:    restored,
		Message:  fmt.Sprintf("已撤销，恢复 %d 个文件的原始键名与引用", len(restored)),
	}
	s.results.Add(body.Object, body.Filter, SavedResult{
		Action: "undo", Applied: true, Updated: restored, Message: resp.Message,
	})
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleResults(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, map[string]any{
		"object":  q.Get("object"),
		"filter":  q.Get("filter"),
		"results": s.results.List(q.Get("object"), q.Get("filter")),
	})
}

func (s *server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := resetFixtures(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": " fixtures 已重置"})
}
