package server

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"example.com/typoadapter/internal/config"
	"example.com/typoadapter/internal/migrate"
	"example.com/typoadapter/internal/store"
)

// Server wires the store, migration engine and static web assets.
type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

// New builds the HTTP handler.
func New(st *store.Store, webDir string) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes(webDir)
	return s
}

func (s *Server) routes(webDir string) {
	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/config", s.handleConfig)
	s.mux.HandleFunc("/api/config/{script}", s.handleScript)
	s.mux.HandleFunc("/api/config/{script}/reset", s.handleResetScript)
	s.mux.HandleFunc("/api/migrate/restore", s.handleRestore)
	s.mux.Handle("/", http.FileServer(http.Dir(webDir)))
}

// ServeHTTP makes Server an http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.reportHealth(w)
	case http.MethodPut:
		s.handleSetHealth(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "use GET or PUT")
	}
}

func (s *Server) reportHealth(w http.ResponseWriter) {
	state := s.store.Health()
	if state == store.HealthDown {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": state})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": state})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleGetConfig(w, r)
	case http.MethodPut:
		s.handlePutConfig(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "use GET or PUT")
	}
}

func (s *Server) handleScript(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleGetScript(w, r)
	case http.MethodPut:
		s.handlePutScript(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "use GET or PUT")
	}
}

type healthRequest struct {
	Status string `json:"status"`
}

func (s *Server) handleSetHealth(w http.ResponseWriter, r *http.Request) {
	var req healthRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.store.SetHealth(req.Status) {
		writeError(w, http.StatusBadRequest, `status must be "ok" or "down"`)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": s.store.Health()})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	if s.requireHealthy(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, s.store.Config())
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	if s.requireHealthy(w, r) {
		return
	}
	var next config.ScriptsConfig
	if err := decodeBody(r, &next); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := config.ValidateAll(next); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.ReplaceAll(next)
	writeJSON(w, http.StatusOK, s.store.Config())
}

func (s *Server) handleGetScript(w http.ResponseWriter, r *http.Request) {
	if s.requireHealthy(w, r) {
		return
	}
	script, ok := scriptParam(w, r)
	if !ok {
		return
	}
	entry, ok := s.store.Script(script)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown script")
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handlePutScript(w http.ResponseWriter, r *http.Request) {
	if s.requireHealthy(w, r) {
		return
	}
	script, ok := scriptParam(w, r)
	if !ok {
		return
	}
	var next config.TypographyConfig
	if err := decodeBody(r, &next); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := config.ValidateOne(script, next); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.store.ReplaceScript(script, next)
	entry, _ := s.store.Script(script)
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleResetScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	if s.requireHealthy(w, r) {
		return
	}
	script, ok := scriptParam(w, r)
	if !ok {
		return
	}
	entry := s.store.ResetScript(script)
	writeJSON(w, http.StatusOK, map[string]any{
		"script":  string(script),
		"config":  entry,
		"message": "restored built-in defaults for target script only",
	})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	if s.requireHealthy(w, r) {
		return
	}
	var legacy migrate.LegacyRequest
	if err := decodeBody(r, &legacy); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := migrate.Restore(legacy)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := config.ValidateAll(report.Config); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.ReplaceAll(report.Config)
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) requireHealthy(w http.ResponseWriter, r *http.Request) bool {
	if s.store.Health() == store.HealthDown {
		writeError(w, http.StatusServiceUnavailable, "service is set to down; retry locally or switch health back to ok")
		return true
	}
	return false
}

func scriptParam(w http.ResponseWriter, r *http.Request) (config.ScriptKey, bool) {
	script := config.ScriptKey(r.PathValue("script"))
	if !script.Valid() {
		writeError(w, http.StatusBadRequest, "unknown script: "+string(script))
		return "", false
	}
	return script, true
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON body: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	if dec.More() {
		return errors.New("invalid JSON body: unexpected trailing data")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
