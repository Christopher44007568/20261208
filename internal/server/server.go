package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"refgraph-editor/internal/refgraph"
)

// webAssets contains the single-page editor (HTML/CSS/ES modules). It is
// embedded into the binary so the server needs no external files and makes
// no network requests.
//
//go:embed webassets
var webAssets embed.FS

// Server wires the structured reference graph updater to HTTP and serves the
// embedded editor.
type Server struct {
	updater *refgraph.Updater
	mux     *http.ServeMux
}

// New creates a server with a fresh in-memory seeded graph.
func New() *Server {
	return NewWithUpdater(refgraph.NewUpdater(refgraph.NewMemoryRepository()))
}

// NewWithUpdater constructs a server around a caller-supplied updater, which
// is useful for tests that inject a stub repository.
func NewWithUpdater(u *refgraph.Updater) *Server {
	s := &Server{updater: u, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler returns the HTTP handler (used by main and httptest).
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/dependencies", s.handleDependencies)
	s.mux.HandleFunc("POST /api/rename", s.handleRename)
	s.mux.HandleFunc("POST /api/references", s.handleAddReference)
	s.mux.HandleFunc("POST /api/delete", s.handleDelete)
	s.mux.HandleFunc("POST /api/undo", s.handleUndo)
	s.mux.HandleFunc("POST /api/reset", s.handleReset)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	staticSub, err := fs.Sub(webAssets, "webassets")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServer(http.FS(staticSub)))
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.updater.State())
}

func (s *Server) handleDependencies(w http.ResponseWriter, r *http.Request) {
	bizNo := r.URL.Query().Get("bizNo")
	deps, node, err := s.updater.Dependencies(bizNo)
	if err != nil {
		writeReasonError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"bizNo":        node.BizNo,
		"node":         node,
		"count":        len(deps),
		"dependencies": deps,
	})
}

type renameRequest struct {
	BizNo   string `json:"bizNo"`
	NewName string `json:"newName"`
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req renameRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": refgraph.ErrInvalidInput})
		return
	}
	result, state, err := s.updater.Rename(req.BizNo, req.NewName)
	if err != nil {
		writeReasonError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result, "state": state})
}

func (s *Server) handleAddReference(w http.ResponseWriter, r *http.Request) {
	var req refgraph.AddReferenceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": refgraph.ErrInvalidInput})
		return
	}
	result, state, err := s.updater.AddReference(req)
	if err != nil {
		writeReasonError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result, "state": state})
}

type deleteRequest struct {
	BizNo string `json:"bizNo"`
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req deleteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": refgraph.ErrInvalidInput})
		return
	}
	result, state, err := s.updater.DeleteNode(req.BizNo)
	if err != nil {
		writeReasonError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result, "state": state})
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	// Body is optional; the editor always posts {}.
	_ = decodeJSON(w, r, &struct{}{})
	result, state, err := s.updater.Undo()
	if err != nil {
		writeReasonError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result, "state": state})
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"state": s.updater.Reset()})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		return errors.New("请求体不是合法的 JSON：" + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeReasonError(w http.ResponseWriter, err error) {
	var reason *refgraph.ReasonError
	if errors.As(err, &reason) {
		status := http.StatusBadRequest
		switch reason.Code {
		case refgraph.ErrNotFound:
			status = http.StatusNotFound
		case refgraph.ErrConflict:
			status = http.StatusConflict
		case refgraph.ErrRepository:
			status = http.StatusInternalServerError
		}
		writeJSON(w, status, map[string]any{"error": reason.Reason, "code": reason.Code})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": "结构化引用图更新失败：" + err.Error(), "code": "internal",
	})
}
