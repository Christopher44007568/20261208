package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"snapshotcomparator/internal/snapshot"
)

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/snapshots", s.handleList)
	s.mux.HandleFunc("POST /api/snapshots", s.handleCreate)
	s.mux.HandleFunc("GET /api/snapshots/{name}", s.handleGet)
	s.mux.HandleFunc("DELETE /api/snapshots/{name}", s.handleDelete)
	s.mux.HandleFunc("GET /api/diff", s.handleDiff)
	s.mux.HandleFunc("POST /api/diff", s.handleDiffWorking)
	s.mux.HandleFunc("/", s.handleStatic)
}

func (s *Server) handleList(w http.ResponseWriter, _ *http.Request) {
	metas, err := s.store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err, false)
		return
	}
	writeJSON(w, http.StatusOK, metas)
}

type createRequest struct {
	Name     string            `json:"name"`
	Entities []snapshot.Entity `json:"entities"`
}

type createResponse struct {
	Snapshot snapshot.Snapshot `json:"snapshot"`
	Version  string            `json:"version"`
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid JSON body"), false)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, errors.New("snapshot name must not be empty"), false)
		return
	}
	if req.Entities == nil {
		req.Entities = []snapshot.Entity{}
	}

	snap, version, err := s.store.Save(req.Name, req.Entities)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err, false)
		return
	}
	w.Header().Set("X-Snapshot-Version", version)
	writeJSON(w, http.StatusCreated, createResponse{Snapshot: snap, Version: version})
}

type snapshotResponse struct {
	Snapshot snapshot.Snapshot `json:"snapshot"`
	Version  string            `json:"version"`
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	snap, version, err := s.store.Load(name)
	if err != nil {
		status, corrupt := storeErrorStatus(err)
		writeError(w, status, err, corrupt)
		return
	}
	w.Header().Set("X-Snapshot-Version", version)
	writeJSON(w, http.StatusOK, snapshotResponse{Snapshot: snap, Version: version})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.store.Delete(name); err != nil {
		status, corrupt := storeErrorStatus(err)
		writeError(w, status, err, corrupt)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDiff compares two stored snapshots: GET /api/diff?base=A&head=B.
// Both snapshot versions are echoed back so the page can detect stale
// selection after returning from the background.
func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	baseName := r.URL.Query().Get("base")
	headName := r.URL.Query().Get("head")
	if baseName == "" || headName == "" {
		writeError(w, http.StatusBadRequest, errors.New("base and head query parameters are required"), false)
		return
	}

	baseSnap, baseVersion, err := s.store.Load(baseName)
	if err != nil {
		status, corrupt := storeErrorStatus(err)
		writeError(w, status, err, corrupt)
		return
	}
	headSnap, headVersion, err := s.store.Load(headName)
	if err != nil {
		status, corrupt := storeErrorStatus(err)
		writeError(w, status, err, corrupt)
		return
	}

	diff := snapshot.Compare(baseSnap, headSnap)
	w.Header().Set("X-Snapshot-Version", baseVersion+","+headVersion)
	writeJSON(w, http.StatusOK, diff)
}

type workingDiffRequest struct {
	Base     string            `json:"base"`
	Entities []snapshot.Entity `json:"entities"`
}

// handleDiffWorking compares a stored base snapshot against in-memory working
// data that has not been saved as a snapshot.
func (s *Server) handleDiffWorking(w http.ResponseWriter, r *http.Request) {
	var req workingDiffRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("invalid JSON body"), false)
		return
	}
	if req.Base == "" {
		writeError(w, http.StatusBadRequest, errors.New("base snapshot name is required"), false)
		return
	}
	if req.Entities == nil {
		req.Entities = []snapshot.Entity{}
	}

	baseSnap, baseVersion, err := s.store.Load(req.Base)
	if err != nil {
		status, corrupt := storeErrorStatus(err)
		writeError(w, status, err, corrupt)
		return
	}

	headSnap := snapshot.Snapshot{Name: "working", Entities: req.Entities}
	diff := snapshot.Compare(baseSnap, headSnap)
	w.Header().Set("X-Snapshot-Version", baseVersion)
	writeJSON(w, http.StatusOK, diff)
}
