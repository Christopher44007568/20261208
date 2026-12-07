package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"outline-reorderer/internal/outline"
)

type server struct {
	store *outline.Store
}

func main() {
	s := &server{store: outline.Seed()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/changes", s.handleChanges)
	mux.HandleFunc("POST /api/preview", s.handlePreview)
	mux.HandleFunc("POST /api/apply", s.handleApply)
	mux.HandleFunc("POST /api/undo", s.handleUndo)
	mux.Handle("/", http.FileServer(http.Dir("static")))
	addr := ":18080"
	log.Println("outline reorderer listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

type moveRequest struct {
	Op        outline.MoveOp `json:"op"`
	Collapsed []string       `json:"collapsed"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if errors.Is(err, outline.ErrInvalidMove) {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func collapsedSet(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.State())
}

func (s *server) handleChanges(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.Atoi(r.URL.Query().Get("since"))
	version, entries := s.store.ChangesSince(since)
	writeJSON(w, http.StatusOK, map[string]any{
		"version": version,
		"entries": entries,
	})
}

func (s *server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req moveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	version, affected, err := s.store.Preview(req.Op, collapsedSet(req.Collapsed))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":  version,
		"affected": affected,
	})
}

func (s *server) handleApply(w http.ResponseWriter, r *http.Request) {
	var req moveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	entry, affected, err := s.store.Apply(req.Op, collapsedSet(req.Collapsed))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entry":    entry,
		"affected": affected,
		"state":    s.store.State(),
	})
}

func (s *server) handleUndo(w http.ResponseWriter, r *http.Request) {
	entry, err := s.store.Undo()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entry": entry,
		"state": s.store.State(),
	})
}
