package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

// recordStore 是线程安全的内存记录存储，业务事件与诊断信息分别使用独立实例。
type recordStore struct {
	mu    sync.Mutex
	items []map[string]any
}

func (s *recordStore) add(entry map[string]any) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry["receivedAt"] = time.Now().UTC().Format(time.RFC3339)
	s.items = append(s.items, entry)
	return entry
}

func (s *recordStore) list() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]map[string]any, len(s.items))
	copy(out, s.items)
	return out
}

var (
	businessEvents = &recordStore{}
	diagnostics    = &recordStore{}
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// testEndpointHandler 是提供给“组件状态探测面板”的 Go 测试端点：
// 始终返回失败响应，并携带明确状态，便于面板验证失败状态的展示与记录。
func testEndpointHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"status":    "failed",
		"code":      "PROBE_TEST_ENDPOINT_FAILURE",
		"message":   "测试端点按约定返回失败响应，用于组件状态探测面板验证失败状态展示",
		"endpoint":  r.URL.Path,
		"component": r.URL.Query().Get("component"),
		"version":   r.URL.Query().Get("version"),
	})
}

// collectHandler 接收 JSON 记录写入指定存储（业务事件或诊断信息）。
func collectHandler(store *recordStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var entry map[string]any
		if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"status": "rejected",
				"error":  "invalid JSON body",
			})
			return
		}
		writeJSON(w, http.StatusCreated, store.add(entry))
	}
}

func listHandler(store *recordStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"items": store.list()})
	}
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/test-endpoint", testEndpointHandler)
	mux.HandleFunc("POST /api/events", collectHandler(businessEvents))
	mux.HandleFunc("GET /api/events", listHandler(businessEvents))
	mux.HandleFunc("POST /api/diagnostics", collectHandler(diagnostics))
	mux.HandleFunc("GET /api/diagnostics", listHandler(diagnostics))
	mux.Handle("/", http.FileServer(http.Dir("web")))
	return mux
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("组件状态探测演示服务监听 %s", addr)
	log.Fatal(http.ListenAndServe(addr, newMux()))
}
