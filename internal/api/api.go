// Package api wires the proxy and staging store into HTTP routes for the
// container-query fallback lab.
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"cqlab/internal/proxy"
	"cqlab/internal/staging"
)

type Handler struct {
	Proxy   *proxy.Proxy
	Staging *staging.Store
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/proxy/mode", h.Proxy.HandleMode)
	mux.HandleFunc("/api/proxy/metrics", h.Proxy.HandleMetrics)
	mux.HandleFunc("/api/staging", h.handleStagingCollection)
	mux.HandleFunc("/api/staging/", h.handleStagingItem)
	mux.HandleFunc("POST /api/sources/{sourceID}/deleted", h.HandleSourceDeleted)
	mux.HandleFunc("/api/upstream/", h.Proxy.HandleProxy)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handler) handleStagingCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"records": h.Staging.List()})
	case http.MethodPost:
		var rec staging.Record
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		created, err := h.Staging.Create(rec)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *Handler) handleStagingItem(w http.ResponseWriter, r *http.Request) {
	// Paths: /api/staging/{taskID}[/resume|/submit|/source-deleted]
	taskID, action, ok := splitPath(r.URL.Path)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown path"})
		return
	}

	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			rec, err := h.Staging.Get(taskID)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, rec)
		case http.MethodPatch:
			var patch map[string]any
			if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
				return
			}
			rec, err := h.Staging.UpdatePayload(taskID, patch)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, rec)
		default:
			w.Header().Set("Allow", "GET, PATCH")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}

	case "resume":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		rec, err := h.Staging.Resume(taskID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rec)

	case "submit":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		rec, err := h.Staging.Submit(taskID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rec)

	case "source-deleted":
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		// item-level source deletion for convenience; collection-level
		// bulk marking is done via POST /api/sources/{id}/deleted.
		rec, err := h.Staging.Get(taskID)
		if err != nil {
			writeError(w, err)
			return
		}
		n, err := h.Staging.MarkSourceDeleted(rec.SourceID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"orphaned": n, "sourceId": rec.SourceID})

	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown action"})
	}
}

// HandleSourceDeleted bulk-marks records whose source object was deleted.
func (h *Handler) HandleSourceDeleted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	sourceID := r.PathValue("sourceID")
	if sourceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing source id"})
		return
	}
	n, err := h.Staging.MarkSourceDeleted(sourceID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orphaned": n, "sourceId": sourceID})
}

func splitPath(p string) (taskID, action string, ok bool) {
	// strip "/api/staging/"
	rest := p[len("/api/staging/"):]
	if rest == "" {
		return "", "", false
	}
	parts := splitSlash(rest)
	switch len(parts) {
	case 1:
		return parts[0], "", true
	case 2:
		return parts[0], parts[1], true
	default:
		return "", "", false
	}
}

func splitSlash(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

func writeError(w http.ResponseWriter, err error) {
	if errors.Is(err, staging.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}
