package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type server struct {
	store *Store
	static http.Handler
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (srv *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/identity", srv.handleIdentity)
	mux.HandleFunc("POST /api/graph/sync", srv.handleSync)
	mux.HandleFunc("GET /api/annotations", srv.handleListAnnotations)
	mux.HandleFunc("POST /api/tasks", srv.handleSubmitTask)
	mux.HandleFunc("GET /api/tasks", srv.handleListTasks)
	mux.HandleFunc("POST /api/tasks/", srv.handleRetryTask) // /api/tasks/{id}/retry
	mux.HandleFunc("POST /api/replay", srv.handleReplay)
	mux.HandleFunc("POST /api/import", srv.handleImport)
	mux.Handle("/", srv.static)
	return mux
}

// handleIdentity issues a fresh task identity, expiring the previous one.
// Clients call this on load and whenever the page becomes visible again.
func (srv *server) handleIdentity(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, srv.store.IssueIdentity())
}

func (srv *server) handleSync(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LiveObjects []string `json:"liveObjects"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	srv.store.SyncLiveObjects(body.LiveObjects)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (srv *server) handleListAnnotations(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"annotations": srv.store.ListAnnotations(),
		"quarantine":  srv.store.Quarantine,
	})
}

func (srv *server) handleSubmitTask(w http.ResponseWriter, r *http.Request) {
	var t Task
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if t.TaskID == "" {
		writeErr(w, http.StatusBadRequest, "taskId required")
		return
	}
	if err := srv.store.SubmitTask(&t); err != nil {
		if errors.Is(err, ErrStaleIdentity) {
			writeErr(w, http.StatusConflict, "stale_identity")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, srv.store.Tasks[t.TaskID])
}

func (srv *server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, srv.store.ListTasks())
}

func (srv *server) handleRetryTask(w http.ResponseWriter, r *http.Request) {
	// path: /api/tasks/{id}/retry
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/tasks/"), "/")
	if len(parts) != 2 || parts[1] != "retry" {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	var body struct {
		Identity string `json:"identity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	t, err := srv.store.RetryTask(parts[0], body.Identity)
	if err != nil {
		if errors.Is(err, ErrStaleIdentity) {
			writeErr(w, http.StatusConflict, "stale_identity")
			return
		}
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (srv *server) handleReplay(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, srv.store.Replay())
}

func (srv *server) handleImport(w http.ResponseWriter, r *http.Request) {
	var p ImportPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if p.DatasetID == "" {
		writeErr(w, http.StatusBadRequest, "datasetId required")
		return
	}
	writeJSON(w, http.StatusOK, srv.store.Import(p))
}
