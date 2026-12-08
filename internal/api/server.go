package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"multidim-query-builder/internal/builder"
	"multidim-query-builder/internal/store"
	"multidim-query-builder/internal/stub"
)

type Server struct {
	Samples     builder.SampleData
	Stub        *stub.Manager
	Saved       *store.Store
	SaveLatency time.Duration
	Static      http.Handler
}

func New(samples builder.SampleData, stubManager *stub.Manager, savedStore *store.Store, saveLatency time.Duration, static http.Handler) *Server {
	return &Server{
		Samples:     samples,
		Stub:        stubManager,
		Saved:       savedStore,
		SaveLatency: saveLatency,
		Static:      static,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/stub", s.handleStubState)
	mux.HandleFunc("POST /api/stub/mode", s.handleStubMode)
	mux.HandleFunc("GET /api/samples", s.handleSamples)
	mux.HandleFunc("POST /api/builder/evaluate", s.handleEvaluate)
	mux.HandleFunc("GET /api/queries", s.handleListQueries)
	mux.HandleFunc("POST /api/queries", s.handleSaveQuery)
	mux.HandleFunc("DELETE /api/queries/{id}", s.handleDeleteQuery)
	if s.Static != nil {
		mux.Handle("GET /", s.Static)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		mux.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, status int, code, message string, retryable bool, details any) {
	writeJSON(w, status, map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":      code,
			"message":   message,
			"retryable": retryable,
			"details":   details,
		},
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是有效 JSON："+err.Error(), false, nil)
		return false
	}
	return true
}

func sleepContext(r *http.Request, duration time.Duration) bool {
	if duration <= 0 {
		return true
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-r.Context().Done():
		return false
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "multidim-query-builder",
		"time":    time.Now(),
	})
}

func (s *Server) handleStubState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": s.Stub.State()})
}

func (s *Server) handleStubMode(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Mode string `json:"mode"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Mode != stub.ModeHealthy && request.Mode != stub.ModeFailure {
		writeAPIError(w, http.StatusBadRequest, "INVALID_STUB_MODE", `mode 只支持 "healthy" 或 "failure"。`, false, map[string]string{"mode": request.Mode})
		return
	}
	state := s.Stub.SetMode(request.Mode)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": state})
}

func (s *Server) handleSamples(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": s.Samples})
}

func (s *Server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	if s.Stub.Fail() {
		state := s.Stub.State()
		writeAPIError(w, http.StatusServiceUnavailable, state.Code, state.Message, true, map[string]string{"mode": state.Mode})
		return
	}

	var request builder.EvaluateRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	delay := time.Duration(request.DelayMs) * time.Millisecond
	if request.DelayMs < 0 {
		delay = 0
	}
	if delay > 3*time.Second {
		delay = 3 * time.Second
	}
	if !sleepContext(r, delay) {
		return
	}
	result := builder.EvaluateQuery(s.Samples, request.Query)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"data":   result,
		"stub":   s.Stub.State(),
		"server": "go-builder-stub",
	})
}

func (s *Server) handleListQueries(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": map[string]any{"queries": s.Saved.List()}})
}

func (s *Server) handleSaveQuery(w http.ResponseWriter, r *http.Request) {
	var request builder.SaveRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if !sleepContext(r, s.SaveLatency) {
		return
	}
	saved := s.Saved.Save(request)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "data": map[string]any{"savedQuery": saved}})
}

func (s *Server) handleDeleteQuery(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.Saved.Delete(id) {
		writeAPIError(w, http.StatusNotFound, "SAVED_QUERY_NOT_FOUND", "保存的查询不存在或已被删除。", false, map[string]string{"id": id})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "data": map[string]any{"deleted": true, "id": id}})
}
