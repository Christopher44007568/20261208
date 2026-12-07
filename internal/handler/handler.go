package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"hiertable/internal/table"
)

type Handler struct {
	mgr *Manager
}

func New(mgr *Manager) *Handler {
	return &Handler{mgr: mgr}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/empty", h.empty)
	mux.HandleFunc("POST /api/sessions", h.createSession)
	mux.HandleFunc("GET /api/sessions/{id}/table", h.getTable)
	mux.HandleFunc("POST /api/sessions/{id}/reset", h.reset)
	mux.HandleFunc("POST /api/sessions/{id}/move", h.move)
	mux.HandleFunc("POST /api/sessions/{id}/selection", h.selection)
	mux.HandleFunc("POST /api/sessions/{id}/batch", h.batch)
	mux.HandleFunc("POST /api/sessions/{id}/undo", h.undo)
	mux.HandleFunc("POST /api/sessions/{id}/skip", h.skip)
	mux.HandleFunc("POST /api/sessions/{id}/cancel", h.cancel)
	mux.HandleFunc("POST /api/sessions/{id}/resume", h.resume)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, table.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, table.ErrTaskCancelled):
		status = http.StatusConflict
	case errors.Is(err, table.ErrCycle), errors.Is(err, table.ErrRefBroken):
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return false
	}
	return true
}

func (h *Handler) empty(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, EmptyTable())
}

type createResp struct {
	SessionID string `json:"sessionId"`
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request) {
	id := newSessionID()
	h.mgr.GetOrCreate(id)
	writeJSON(w, http.StatusCreated, createResp{SessionID: id})
}

func (h *Handler) getTable(w http.ResponseWriter, r *http.Request) {
	store, ok := h.mgr.Get(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "session not found"})
		return
	}
	writeJSON(w, http.StatusOK, store.View())
}

func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	store := h.mgr.Reset(r.PathValue("id"))
	writeJSON(w, http.StatusOK, store.View())
}
