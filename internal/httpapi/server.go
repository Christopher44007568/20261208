package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Christopher44007568/20261208/internal/domain"
	"github.com/Christopher44007568/20261208/internal/simulator"
	"github.com/Christopher44007568/20261208/internal/store"
)

type Server struct {
	dataset *domain.Dataset
	sim     *simulator.Simulator
	store   *store.Store
}

func New(dataset *domain.Dataset, sim *simulator.Simulator, st *store.Store) *Server {
	return &Server{dataset: dataset, sim: sim, store: st}
}

func (s *Server) Handler(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/versions", s.handleVersions)
	mux.HandleFunc("POST /api/simulator/compare", s.handleCompare)
	mux.HandleFunc("GET /api/simulator/log", s.handleSimLog)
	mux.HandleFunc("POST /api/simulator/reset-log", s.handleResetLog)
	mux.HandleFunc("GET /api/notes", s.handleNotes)
	mux.HandleFunc("GET /api/notes/all", s.handleAllNotes)
	mux.HandleFunc("POST /api/notes/batch", s.handleBatchNotes)
	mux.HandleFunc("DELETE /api/notes/{id}", s.handleDeleteNote)
	mux.HandleFunc("GET /api/layout", s.handleGetLayout)
	mux.HandleFunc("PUT /api/layout", s.handlePutLayout)
	mux.HandleFunc("GET /api/views", s.handleViews)
	mux.HandleFunc("POST /api/views", s.handleCreateView)
	mux.HandleFunc("DELETE /api/views/{id}", s.handleDeleteView)
	mux.HandleFunc("GET /api/export/diff", s.handleExport)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpError(w, http.StatusNotFound, "not_found", "unknown API route")
	})
	if static != nil {
		mux.Handle("/", static)
	} else {
		mux.Handle("/", http.NotFoundHandler())
	}
	return withHeaders(mux)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"service":    "interactive-diff-matrix",
		"version":    "1.0.0",
		"versions":   len(s.dataset.Versions()),
		"latencyMs":  s.sim.Latency().Milliseconds(),
		"simulation": "queued",
		"time":       time.Now().UTC(),
	})
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "versions": s.dataset.Versions()})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	var req simulator.CompareRequest
	if err := decodeJSON(r, &req); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := s.validPair(req.Left, req.Right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_compare", err.Error())
		return
	}
	if strings.TrimSpace(req.ClientRequestID) == "" {
		req.ClientRequestID = fmt.Sprintf("auto-%d", time.Now().UnixNano())
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	resp, err := s.sim.Compare(ctx, req)
	if err != nil {
		writeCompareError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "comparison": resp.Comparison, "sim": resp.Sim})
}

func (s *Server) handleSimLog(w http.ResponseWriter, r *http.Request) {
	calls := s.sim.Log()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "calls": calls, "latencyMs": s.sim.Latency().Milliseconds(),
	})
}

func (s *Server) handleResetLog(w http.ResponseWriter, r *http.Request) {
	s.sim.ResetLog()
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "calls": s.sim.Log()})
}

func (s *Server) handleNotes(w http.ResponseWriter, r *http.Request) {
	left, right := r.URL.Query().Get("left"), r.URL.Query().Get("right")
	if err := s.validPair(left, right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	notes, err := s.store.Notes(left, right)
	if err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "left": left, "right": right,
		"notes": notes, "otherScopes": s.store.NotesByScope(),
	})
}

func (s *Server) handleAllNotes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "notes": s.store.AllNotes(), "scopes": s.store.NotesByScope(),
	})
}

func (s *Server) handleBatchNotes(w http.ResponseWriter, r *http.Request) {
	var req store.BatchRequest
	if err := decodeJSON(r, &req); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := s.validPair(req.Left, req.Right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	result, err := s.store.AddNotes(req)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrInvalidInput) {
			status = http.StatusUnprocessableEntity
		}
		httpError(w, status, "invalid_note", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status": "ok", "created": result.Created, "scope": result.Scope,
		"otherScopes": result.OtherScopes, "deduplicated": result.Deduplicated,
	})
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteNote(id); err != nil {
		httpError(w, http.StatusNotFound, "not_found", "note not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "deleted": id})
}

func (s *Server) handleGetLayout(w http.ResponseWriter, r *http.Request) {
	left, right := r.URL.Query().Get("left"), r.URL.Query().Get("right")
	if err := s.validPair(left, right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	layout, found, err := s.store.Layout(left, right)
	if err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "found": found, "layout": layout})
}

func (s *Server) handlePutLayout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Left  string          `json:"left"`
		Right string          `json:"right"`
		State json.RawMessage `json:"state"`
	}
	if err := decodeJSON(r, &req); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := s.validPair(req.Left, req.Right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	layout, err := s.store.PutLayout(req.Left, req.Right, req.State)
	if err != nil {
		httpError(w, http.StatusUnprocessableEntity, "invalid_layout", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "layout": layout})
}

func (s *Server) handleViews(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "views": s.store.Views()})
}

func (s *Server) handleCreateView(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string          `json:"name"`
		Left  string          `json:"left"`
		Right string          `json:"right"`
		State json.RawMessage `json:"state"`
	}
	if err := decodeJSON(r, &req); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := s.validPair(req.Left, req.Right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	view, err := s.store.CreateView(req.Name, req.Left, req.Right, req.State)
	if err != nil {
		httpError(w, http.StatusUnprocessableEntity, "invalid_view", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"status": "ok", "view": view})
}

func (s *Server) handleDeleteView(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteView(id); err != nil {
		httpError(w, http.StatusNotFound, "not_found", "view not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "deleted": id})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	left, right := r.URL.Query().Get("left"), r.URL.Query().Get("right")
	if err := s.validPair(left, right); err != nil {
		httpError(w, http.StatusBadRequest, "invalid_compare", err.Error())
		return
	}
	cmp, err := s.dataset.Compare(left, right)
	if err != nil {
		httpError(w, http.StatusBadRequest, "invalid_compare", err.Error())
		return
	}
	notes, err := s.store.Notes(left, right)
	if err != nil {
		httpError(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	doc := buildExport(cmp, notes, parseExportOptions(r))
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "csv"
	}
	filename := fmt.Sprintf("diff-%s-%s-%s.%s", left, right, time.Now().Format("20060102"), format)
	switch format {
	case "csv":
		writeExportCSV(w, filename, doc)
	case "json":
		writeExportJSON(w, filename, doc)
	default:
		httpError(w, http.StatusBadRequest, "invalid_format", "format must be csv or json")
	}
}

func (s *Server) validPair(left, right string) error {
	left, right = strings.TrimSpace(left), strings.TrimSpace(right)
	if left == "" || right == "" {
		return errors.New("left and right versions are required")
	}
	if left == right {
		return errors.New("left and right versions must differ")
	}
	if _, ok := s.dataset.Version(left); !ok {
		return fmt.Errorf("unknown version %q", left)
	}
	if _, ok := s.dataset.Version(right); !ok {
		return fmt.Errorf("unknown version %q", right)
	}
	return nil
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("request body is empty")
		}
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeCompareError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		httpError(w, http.StatusGatewayTimeout, "simulator_timeout", err.Error())
	case errors.Is(err, simulator.ErrClosed):
		httpError(w, http.StatusServiceUnavailable, "simulator_closed", err.Error())
	default:
		httpError(w, http.StatusBadRequest, "compare_failed", err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func httpError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"status": "error",
		"error":  map[string]string{"code": code, "message": message},
	})
}
