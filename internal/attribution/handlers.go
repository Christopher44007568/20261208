package attribution

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Handler exposes the versioned attribution API:
//
//	POST /api/{version}/attribution                     upload a report/action
//	GET  /api/{version}/attribution?sessionId=...       fetch one session
//	GET  /api/{version}/attribution                     list sessions (version only)
//
// The {version} path segment selects the storage bucket; a payload declaring
// a different schemaVersion is rejected with 409 so old results are never
// mixed into the current version's data.
type Handler struct {
	store *Store
}

// NewHandler builds a Handler on top of the given store.
func NewHandler(store *Store) *Handler {
	return &Handler{store: store}
}

// Routes returns an http.Handler with the versioned API mounted.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", h.serve)
	return mux
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] != "attribution" {
		http.NotFound(w, r)
		return
	}
	version := parts[0]

	switch r.Method {
	case http.MethodPost:
		h.post(w, r, version)
	case http.MethodGet:
		h.get(w, r, version)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) post(w http.ResponseWriter, r *http.Request, version string) {
	var report Report
	if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if err := h.store.Put(version, report); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrVersionMismatch) {
			status = http.StatusConflict
		}
		http.Error(w, err.Error(), status)
		return
	}
	writeJSON(w, http.StatusAccepted, newReceipt(report.SessionID))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, version string) {
	sessionID := r.URL.Query().Get("sessionId")
	if sessionID == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"schemaVersion": version,
			"sessions":      h.store.List(version),
		})
		return
	}
	report, err := h.store.Get(version, sessionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
