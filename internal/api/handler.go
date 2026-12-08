// Package api exposes the sample HTTP interface for the clipboard capability
// fallback. Every response envelope includes a monotonically increasing
// version so repeatable tests can assert exact server-side states.
package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"clipfallback/internal/store"
)

// Response is the common envelope. Version is always present, including on
// error responses, which makes the response version a reliable checkpoint.
type Response struct {
	ID       string              `json:"id,omitempty"`
	Version  int64               `json:"version"`
	Synced   bool                `json:"synced"`
	Replay   bool                `json:"replay"`
	Draft    string              `json:"draft,omitempty"`
	WriteLog []store.WriteRecord `json:"writeLog"`
	Error    string              `json:"error,omitempty"`
}

type contentRequest struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

type writeRequest struct {
	ID     string `json:"id"`
	Format string `json:"format"`
	Source string `json:"source"`
}

// Handler wires the store into HTTP routes.
type Handler struct {
	Store *store.Store
}

// NewMux builds the mux used by the server and tests.
func (h *Handler) NewMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /api/clipboard/draft", h.draft)
	mux.HandleFunc("POST /api/clipboard/sync", h.sync)
	mux.HandleFunc("POST /api/clipboard/writes", h.write)
	mux.HandleFunc("GET /api/clipboard/versions/{version}", h.atVersion)
	mux.HandleFunc("GET /api/clipboard/{id}", h.get)
	return mux
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload Response) {
	if payload.WriteLog == nil {
		payload.WriteLog = []store.WriteRecord{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeBody(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	return nil
}

func envelopeFrom(id string, entry store.Entry, replay bool) Response {
	return Response{
		ID:       id,
		Version:  entry.Version,
		Synced:   entry.Synced,
		Replay:   replay,
		Draft:    entry.Draft,
		WriteLog: entry.WriteLog,
	}
}

func (h *Handler) draft(w http.ResponseWriter, r *http.Request) {
	var req contentRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, Response{Error: "invalid request body"})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, Response{Error: "id is required"})
		return
	}
	entry, replay := h.Store.UpsertDraft(req.ID, req.Content)
	writeJSON(w, http.StatusOK, envelopeFrom(req.ID, entry, replay))
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	var req contentRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, Response{Error: "invalid request body"})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, Response{Error: "id is required"})
		return
	}
	entry, replay := h.Store.Sync(req.ID, req.Content)
	writeJSON(w, http.StatusOK, envelopeFrom(req.ID, entry, replay))
}

func (h *Handler) write(w http.ResponseWriter, r *http.Request) {
	var req writeRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, Response{Error: "invalid request body"})
		return
	}
	if req.ID == "" || req.Format == "" || req.Source == "" {
		writeJSON(w, http.StatusBadRequest, Response{Error: "id, format and source are required"})
		return
	}
	entry := h.Store.AppendWrite(req.ID, store.WriteRecord{Format: req.Format, Source: req.Source})
	writeJSON(w, http.StatusCreated, envelopeFrom(req.ID, entry, false))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	entry, ok := h.Store.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, envelopeFrom(id, entry, false))
		return
	}
	writeJSON(w, http.StatusOK, envelopeFrom(id, entry, false))
}

func (h *Handler) atVersion(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("version")
	version, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || version < 0 {
		writeJSON(w, http.StatusBadRequest, Response{Error: "invalid version"})
		return
	}
	entries := h.Store.AtVersion(version)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"version": version, "entries": entries})
}
