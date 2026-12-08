package dqrulebench

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
)

//go:embed web
var webAssets embed.FS

// Server is the HTTP response service for the local rule rehearsal bench.
// Every mutating/evaluation endpoint returns an explicit status and stable
// machine-readable error codes.
type Server struct {
	bench *Bench
	mux   *http.ServeMux
}

// NewServer wires all routes around the given bench.
func NewServer(bench *Bench) *Server {
	s := &Server{bench: bench, mux: http.NewServeMux()}
	s.registerRoutes()
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) registerRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/health", s.handleHealth)
	m.HandleFunc("GET /api/boundary", s.handleBoundary)
	m.HandleFunc("POST /api/seed/demo", s.handleSeedDemo)

	m.HandleFunc("GET /api/rules", s.handleListRules)
	m.HandleFunc("POST /api/rules", s.handleCreateRule)
	m.HandleFunc("PUT /api/rules/{id}", s.handleEditRule)
	m.HandleFunc("POST /api/rules/{id}/enabled", s.handleSetRuleEnabled)

	m.HandleFunc("GET /api/samples", s.handleListSamples)
	m.HandleFunc("POST /api/samples", s.handleAddSample)
	m.HandleFunc("POST /api/samples/import", s.handleImportSamples)
	m.HandleFunc("PUT /api/samples/{id}/expected", s.handleSetExpected)

	m.HandleFunc("DELETE /api/objects/{id}", s.handleDeleteObject)

	m.HandleFunc("POST /api/rehearsals", s.handleRehearse)
	m.HandleFunc("GET /api/runs", s.handleListRuns)
	m.HandleFunc("GET /api/runs/{id}", s.handleGetRun)

	m.HandleFunc("POST /api/checkpoints", s.handleCreateCheckpoint)
	m.HandleFunc("GET /api/checkpoints", s.handleListCheckpoints)
	m.HandleFunc("POST /api/checkpoints/{id}/restore", s.handleRestoreCheckpoint)

	m.HandleFunc("GET /api/reviews", s.handleListReviews)
	m.HandleFunc("POST /api/reviews/{id}/confirm", s.handleConfirmReview)
	m.HandleFunc("POST /api/reviews/{id}/reject", s.handleRejectReview)

	m.HandleFunc("GET /api/evidence", s.handleListEvidence)
	m.HandleFunc("GET /api/cells", s.handleListCells)
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	webSub, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("web assets: %v", err)
	}
	m.Handle("GET /", http.FileServerFS(webSub))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, err error) {
	var ae *APIError
	if errors.As(err, &ae) {
		writeJSON(w, ae.HTTP, map[string]any{"ok": false, "error": ae})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"ok":    false,
		"error": &APIError{Code: "internal_error", HTTP: 500, Message: err.Error()},
	})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": &APIError{Code: CodeBadRequest, HTTP: 400, Message: "请求体 JSON 解析失败: " + err.Error()},
		})
		return false
	}
	return true
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": ServiceName, "version": Version, "status": "ok",
		"gen": s.bench.CurrentGen(), "time": nowStamp(),
	})
}

func (s *Server) handleBoundary(w http.ResponseWriter, r *http.Request) {
	report := BuildReport()
	status := http.StatusOK
	if report.Status != "ok" {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, report)
}

func (s *Server) handleSeedDemo(w http.ResponseWriter, r *http.Request) {
	store := s.bench.Store()
	rulesAdded, samplesAdded := SeedDemoData(store)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "status": "seeded",
		"rulesAdded": rulesAdded, "samplesAdded": samplesAdded,
		"rulesTotal": len(store.ListRules()), "samplesTotal": len(store.ListSamples()),
	})
}

func nowStamp() string { return timestamp(systemClock{}.Now()) }
