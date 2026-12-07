package freeze

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Handler exposes the freeze analyzer over HTTP for local development
// of the analysis UI. Every response carries an explicit status.
type Handler struct {
	store *Store
	mux   *http.ServeMux
}

func NewHandler(store *Store) *Handler {
	h := &Handler{store: store, mux: http.NewServeMux()}
	h.mux.HandleFunc("POST /api/sessions", h.createSession)
	h.mux.HandleFunc("GET /api/sessions", h.listSessions)
	h.mux.HandleFunc("POST /api/sessions/{sessionID}/records", h.addRecord)
	h.mux.HandleFunc("GET /api/sessions/{sessionID}/records", h.listRecords)
	h.mux.HandleFunc("GET /api/sessions/{sessionID}/records/{recordID}", h.getRecord)
	h.mux.HandleFunc("POST /api/sessions/{sessionID}/records/{recordID}/recompute", h.recompute)
	h.mux.HandleFunc("POST /api/sessions/{sessionID}/records/{recordID}/fix", h.fixReasons)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

type envelope struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, status string, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	body := map[string]any{"status": status}
	if payload != nil {
		if m, ok := payload.(map[string]any); ok {
			for k, v := range m {
				body[k] = v
			}
		}
	}
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	status := "error"
	switch {
	case errors.Is(err, ErrSessionNotFound), errors.Is(err, ErrRecordNotFound):
		status = "not_found"
	case errors.Is(err, ErrReasonNotFound):
		status = "reason_not_found"
	}
	writeJSON(w, code, status, map[string]any{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, "bad_request", map[string]any{"error": err.Error()})
		return false
	}
	return true
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Scene string `json:"scene"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Scene) == "" {
		writeJSON(w, http.StatusBadRequest, "bad_request", map[string]any{"error": "scene is required"})
		return
	}
	sess := h.store.CreateSession(in.Scene)
	writeJSON(w, http.StatusCreated, StatusCreated, map[string]any{"session": sess})
}

func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, "ok", map[string]any{"sessions": h.store.ListSessions()})
}

func (h *Handler) addRecord(w http.ResponseWriter, r *http.Request) {
	var in AddRecordInput
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Source) == "" {
		writeJSON(w, http.StatusBadRequest, "bad_request", map[string]any{"error": "source is required"})
		return
	}
	rec, created, err := h.store.AddRecord(r.PathValue("sessionID"), in)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if !created {
		// Same source re-entered analysis (e.g. page visible again):
		// it maps to the single existing result.
		writeJSON(w, http.StatusOK, StatusDeduplicated, map[string]any{"record": rec})
		return
	}
	writeJSON(w, http.StatusCreated, StatusCreated, map[string]any{"record": rec})
}

func (h *Handler) listRecords(w http.ResponseWriter, r *http.Request) {
	recs, err := h.store.ListRecords(r.PathValue("sessionID"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, "ok", map[string]any{"records": recs})
}

func (h *Handler) getRecord(w http.ResponseWriter, r *http.Request) {
	rec, err := h.store.GetRecord(r.PathValue("sessionID"), r.PathValue("recordID"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, "ok", map[string]any{"record": rec})
}

func (h *Handler) recompute(w http.ResponseWriter, r *http.Request) {
	var in RenderCompare
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.SubtreeRoot) == "" {
		writeJSON(w, http.StatusBadRequest, "bad_request", map[string]any{"error": "subtreeRoot is required"})
		return
	}
	rec, err := h.store.Recompute(r.PathValue("sessionID"), r.PathValue("recordID"), in)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, StatusRecomputed, map[string]any{"record": rec})
}

func (h *Handler) fixReasons(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReasonIDs []string `json:"reasonIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.ReasonIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, "bad_request", map[string]any{"error": "reasonIds is required"})
		return
	}
	rec, err := h.store.FixReasons(r.PathValue("sessionID"), r.PathValue("recordID"), in.ReasonIDs)
	if err != nil {
		code := http.StatusNotFound
		if errors.Is(err, ErrReasonNotFound) {
			code = http.StatusUnprocessableEntity
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, StatusFixed, map[string]any{"record": rec})
}
