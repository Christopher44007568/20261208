package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"smeditor/internal/fsm"
)

//go:embed all:webassets
var embedded embed.FS

// Server wires the session store to HTTP handlers. It only ever serves the
// embedded local assets plus the JSON API; no external resource is fetched.
type Server struct {
	store *Store
	mux   *http.ServeMux
}

func New() *Server {
	s := &Server{store: NewStore(), mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("POST /api/sessions", s.createSession)
	s.mux.HandleFunc("GET /api/sessions/{id}", s.getSession)
	s.mux.HandleFunc("PUT /api/sessions/{id}/project", s.updateProject)
	s.mux.HandleFunc("POST /api/sessions/{id}/simulate", s.simulate)
	s.mux.HandleFunc("GET /api/sessions/{id}/analysis", s.analysis)
	s.mux.HandleFunc("POST /api/sessions/{id}/publish", s.publish)
	s.mux.HandleFunc("POST /api/sessions/{id}/import", s.importLegacy)
	s.mux.HandleFunc("POST /api/sessions/{id}/map-action", s.mapAction)
	s.mux.HandleFunc("POST /api/sessions/{id}/replay", s.replay)
	s.mux.HandleFunc("GET /api/sessions/{id}/ops", s.getOps)

	assets, err := fs.Sub(embedded, "webassets")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(assets))
	s.mux.Handle("GET /", fileServer)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var project fsm.Project
	if err := json.NewDecoder(r.Body).Decode(&project); err != nil {
		writeError(w, http.StatusBadRequest, "invalid project payload: "+err.Error())
		return
	}
	if project.SchemaVersion == 0 {
		project.SchemaVersion = fsm.CurrentSchemaVersion
	}
	session := s.store.Create(&project)
	analysis := session.Analyzer().Analyze(&project, nil)
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"sessionId": session.ID,
		"project":   &project,
		"analysis":  analysis,
	})
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	session.Lock()
	defer session.Unlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"sessionId":       session.ID,
		"project":         session.Project(),
		"unmappedActions": session.Unmapped(),
		"published":       session.Published(),
		"opCount":         len(session.OpLog()),
	})
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	var project fsm.Project
	if err := json.NewDecoder(r.Body).Decode(&project); err != nil {
		writeError(w, http.StatusBadRequest, "invalid project payload: "+err.Error())
		return
	}
	session.Lock()
	defer session.Unlock()
	analysis := session.Analyzer().Analyze(&project, nil)
	session.SetProject(&project)
	session.SetPublished(false)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"project":  &project,
		"analysis": analysis,
	})
}

func (s *Server) simulate(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	var sc fsm.Scenario
	if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
		writeError(w, http.StatusBadRequest, "invalid scenario: "+err.Error())
		return
	}
	session.Lock()
	defer session.Unlock()
	trace := fsm.Simulate(session.Project(), &sc)
	writeJSON(w, http.StatusOK, trace)
}

func (s *Server) analysis(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	session.Lock()
	defer session.Unlock()
	analysis := session.Analyzer().Analyze(session.Project(), nil)
	writeJSON(w, http.StatusOK, analysis)
}

func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	session.Lock()
	defer session.Unlock()
	analysis := session.Analyzer().Analyze(session.Project(), nil)
	if !analysis.Publishable {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]interface{}{
			"blocked":  true,
			"reason":   "validation errors prevent publishing",
			"analysis": analysis,
		})
		return
	}
	if len(session.Unmapped()) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]interface{}{
			"blocked":         true,
			"reason":          "unmapped legacy actions must be resolved first",
			"unmappedActions": session.Unmapped(),
		})
		return
	}
	session.SetPublished(true)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"blocked":   false,
		"published": true,
		"analysis":  analysis,
	})
}

func (s *Server) importLegacy(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	var legacy fsm.LegacyProject
	if err := json.NewDecoder(r.Body).Decode(&legacy); err != nil {
		writeError(w, http.StatusBadRequest, "invalid legacy payload: "+err.Error())
		return
	}
	session.Lock()
	defer session.Unlock()
	result := fsm.MigrateLegacy(&legacy)
	analysis := session.Analyzer().Analyze(&result.Project, result.ChangedKeys)
	session.SetProject(&result.Project)
	session.SetUnmapped(result.UnmappedActions)
	session.SetPublished(false)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"import":   result,
		"analysis": analysis,
	})
}

func (s *Server) mapAction(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	var req struct {
		LegacyID string `json:"legacyId"`
		Target   string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid mapping: "+err.Error())
		return
	}
	session.Lock()
	defer session.Unlock()
	unmapped := fsm.ApplyActionMapping(session.Project(), session.Unmapped(), req.LegacyID, req.Target)
	filtered := unmapped[:0]
	for _, u := range unmapped {
		if u.LegacyID != req.LegacyID {
			filtered = append(filtered, u)
		}
	}
	session.SetUnmapped(filtered)
	analysis := session.Analyzer().Analyze(session.Project(), []string{"transitions", "actions"})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"project":         session.Project(),
		"unmappedActions": session.Unmapped(),
		"analysis":        analysis,
	})
}

func (s *Server) replay(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	var req struct {
		Ops []fsm.Op `json:"ops"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid replay payload: "+err.Error())
		return
	}
	session.Lock()
	defer session.Unlock()
	result, err := session.Analyzer().Replay(session.Project(), req.Ops)
	if err != nil {
		writeError(w, http.StatusBadRequest, "replay failed: "+err.Error())
		return
	}
	for _, op := range req.Ops {
		session.AppendOp(op)
	}
	session.SetProject(result.Project)
	session.SetPublished(false)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) getOps(w http.ResponseWriter, r *http.Request) {
	session, ok := s.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown session")
		return
	}
	session.Lock()
	defer session.Unlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{"ops": session.OpLog()})
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	if !strings.Contains(msg, " ") {
		msg = "request failed: " + msg
	}
	writeJSON(w, status, map[string]string{"error": msg})
}
