package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"headermap/internal/mapping"
)

// Server wires the mapping store to HTTP handlers and records every request.
type Server struct {
	Store *mapping.Store
	Mux   *http.ServeMux
}

// NewServer builds the HTTP handler tree.
func NewServer(store *mapping.Store) *Server {
	s := &Server{Store: store, Mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.Mux.HandleFunc("GET /api/state", s.handleState)
	s.Mux.HandleFunc("POST /api/mappings/preview", s.handlePreview)
	s.Mux.HandleFunc("POST /api/mappings/apply", s.handleApply)
	s.Mux.HandleFunc("POST /api/headers/reorder", s.handleReorder)
	s.Mux.HandleFunc("POST /api/mappings/undo", s.handleUndo)
	s.Mux.HandleFunc("GET /api/history", s.handleHistory)
	s.Mux.HandleFunc("GET /api/requests", s.handleRequests)
	s.Mux.HandleFunc("GET /", s.handleStatic)
}

type apiError struct {
	Error  string `json:"error"`
	Reason string `json:"reason"`
	Source string `json:"source"`
}

func meta(r *http.Request) (source, entryID string) {
	source = r.Header.Get("X-Entry-Source")
	if source == "" {
		source = r.URL.Query().Get("source")
	}
	if source == "" {
		source = "unknown-entry"
	}
	entryID = r.Header.Get("X-Entry-Id")
	if entryID == "" {
		entryID = r.URL.Query().Get("entryId")
	}
	return source, entryID
}

func (s *Server) writeErr(w http.ResponseWriter, r *http.Request, status int, reason error) {
	source, entryID := meta(r)
	s.Store.RecordRequest(r.Method, r.URL.Path, source, entryID, status, reason.Error())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiError{
		Error:  http.StatusText(status),
		Reason: reason.Error(),
		Source: source,
	})
}

func (s *Server) writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	source, entryID := meta(r)
	s.Store.RecordRequest(r.Method, r.URL.Path, source, entryID, status, "")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("请求体不是合法 JSON: " + err.Error())
	}
	return nil
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, r, http.StatusOK, s.Store.State())
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"readOnly": true,
		"entries":  s.Store.History(),
	})
}

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"requests": s.Store.Requests(),
	})
}
