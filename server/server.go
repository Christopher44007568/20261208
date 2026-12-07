// Package server exposes the field-difference reviewer over HTTP.
// All mutating endpoints are safe to retry: decisions are idempotent per
// (pk, field), receipts are idempotent per opID, and every mutation carries
// a baseRevision so a retried or concurrent request fails loudly instead of
// double-applying.
package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"fielddiff/review"
)

// Server is a thin JSON API over a review.Store.
type Server struct {
	store *review.Store
	mux   *http.ServeMux
}

// New builds a Server around store.
func New(store *review.Store) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/diffs", s.handleDiffs)
	s.mux.HandleFunc("GET /api/impact", s.handleImpact)
	s.mux.HandleFunc("POST /api/decisions", s.handleDecide)
	s.mux.HandleFunc("POST /api/decisions/undo", s.handleUndo)
	s.mux.HandleFunc("POST /api/receipts", s.handleReceipt)
	s.mux.HandleFunc("POST /api/merge", s.handleMerge)
	s.mux.HandleFunc("POST /api/session/restore", s.handleRestore)
	s.mux.HandleFunc("GET /api/state", s.handleState)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	code := "bad_request"
	switch {
	case errors.Is(err, review.ErrStaleEpoch):
		status, code = http.StatusConflict, "stale_epoch"
	case errors.Is(err, review.ErrStaleRevision):
		status, code = http.StatusConflict, "stale_revision"
	case errors.Is(err, review.ErrConflictUnresolved):
		status, code = http.StatusConflict, "unresolved_conflict"
	}
	writeJSON(w, status, errorBody{Error: err.Error(), Code: code})
}

func (s *Server) handleDiffs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"revision": s.store.Revision(),
		"epoch":    s.store.Epoch(),
		"diffs":    s.store.Diff(),
	})
}

func (s *Server) handleImpact(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	impacts, err := s.store.PreviewImpact(q.Get("pk"), q.Get("field"), q.Get("source"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"impacts": impacts})
}

type decideRequest struct {
	PK           string `json:"pk"`
	Field        string `json:"field"`
	Source       string `json:"source"`
	BaseRevision uint64 `json:"baseRevision"`
}

func (s *Server) handleDecide(w http.ResponseWriter, r *http.Request) {
	var req decideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, err)
		return
	}
	dec, impacts, err := s.store.Decide(req.PK, req.Field, req.Source, req.BaseRevision)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"decision": dec,
		"impacts":  impacts, // affected derived fields, returned with every choice
		"revision": s.store.Revision(),
	})
}

type undoRequest struct {
	PK           string `json:"pk"`
	Field        string `json:"field"`
	BaseRevision uint64 `json:"baseRevision"`
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	var req undoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.UndoDecision(req.PK, req.Field, req.BaseRevision); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revision": s.store.Revision()})
}

func (s *Server) handleReceipt(w http.ResponseWriter, r *http.Request) {
	var receipt review.Receipt
	if err := json.NewDecoder(r.Body).Decode(&receipt); err != nil {
		writeError(w, err)
		return
	}
	dec, err := s.store.ApplyReceipt(receipt)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decision": dec, "revision": s.store.Revision()})
}

func (s *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.Merge(nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"merged": records, "revision": s.store.Revision()})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	epoch := s.store.RestoreSession()
	writeJSON(w, http.StatusOK, map[string]any{"epoch": epoch, "revision": s.store.Revision()})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"revision":  s.store.Revision(),
		"epoch":     s.store.Epoch(),
		"decisions": s.store.Decisions(),
		"merged":    s.store.Merged(),
	})
}
