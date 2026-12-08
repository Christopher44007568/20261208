package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/example/cross-iframe-clipboard-negotiator/internal/negotiation"
)

const ServiceName = "cross-iframe-clipboard-negotiator"
const Version = "1.0.0"

type Server struct {
	manager  *negotiation.Manager
	staticFS fs.FS
	logger   *log.Logger
}

func New(manager *negotiation.Manager, staticFS fs.FS, logger *log.Logger) *Server {
	return &Server{manager: manager, staticFS: staticFS, logger: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("POST /api/negotiations", s.handleCreate)
	mux.HandleFunc("GET /api/negotiations", s.handleList)
	mux.HandleFunc("GET /api/negotiations/{id}", s.handleGet)
	mux.HandleFunc("POST /api/negotiations/{id}/execute", s.handleExecute)
	mux.HandleFunc("POST /api/negotiations/{id}/deny", s.handleDeny)
	mux.HandleFunc("POST /api/negotiations/{id}/cancel", s.handleCancel)
	mux.HandleFunc("POST /api/negotiations/{id}/retry", s.handleRetry)
	mux.HandleFunc("GET /api/scenario", s.handleGetScenario)
	mux.HandleFunc("POST /api/scenario", s.handleSetScenario)
	mux.HandleFunc("POST /api/reset", s.handleReset)

	if s.staticFS != nil {
		sub, err := fs.Sub(s.staticFS, "static")
		if err != nil {
			s.logger.Fatalf("static filesystem: %v", err)
		}
		mux.Handle("GET /", http.FileServer(http.FS(sub)))
	}

	return s.securityHeaders(s.requestLog(mux))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "status": "ok", "service": ServiceName, "version": Version,
		"protocol": negotiation.ProtocolVersion, "time": time.Now().UTC(),
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": ServiceName, "version": Version, "protocol": negotiation.ProtocolVersion,
	})
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var input negotiation.CreateInput
	if !decodeJSON(w, r, &input, 1<<20) {
		return
	}
	request, err := s.manager.Create(input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "request": request})
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	requests := s.manager.List(r.URL.Query().Get("hostSessionId"))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "requests": requests})
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	request, err := s.manager.Get(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "request": request})
}

func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	var input negotiation.ExecuteInput
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, &input, 8<<20) {
			return
		}
	}
	request, err := s.manager.Execute(r.PathValue("id"), input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "request": request})
}

func (s *Server) handleDeny(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, &body, 4<<10) {
			return
		}
	}
	if strings.TrimSpace(body.Reason) == "" {
		body.Reason = "user rejected clipboard negotiation"
	}
	request, err := s.manager.Deny(r.PathValue("id"), body.Reason)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "request": request})
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, &body, 4<<10) {
			return
		}
	}
	if strings.TrimSpace(body.Reason) == "" {
		body.Reason = "plugin instance destroyed or request revoked"
	}
	request, err := s.manager.Cancel(r.PathValue("id"), body.Reason)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "request": request})
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	request, err := s.manager.Retry(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "request": request})
}

func (s *Server) handleGetScenario(w http.ResponseWriter, r *http.Request) {
	scenario, active, maxActive, totalCalls := s.manager.ProviderSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "scenario": scenario,
		"concurrency": map[string]int{"active": active, "maxActive": maxActive, "totalCalls": totalCalls},
	})
}

func (s *Server) handleSetScenario(w http.ResponseWriter, r *http.Request) {
	var scenario negotiation.ScenarioConfig
	if !decodeJSON(w, r, &scenario, 4<<10) {
		return
	}
	s.manager.SetScenario(scenario)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scenario": scenario})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	s.manager.Reset()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": map[string]string{
			"code": "invalid_json", "message": err.Error(),
		}})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIError(w http.ResponseWriter, err error) {
	var apiError *negotiation.APIError
	if errors.As(err, &apiError) {
		status := http.StatusBadRequest
		switch apiError.Code {
		case negotiation.CodeNotFound:
			status = http.StatusNotFound
		case negotiation.CodeIdentityConflict, negotiation.CodeTerminal, negotiation.CodeAlreadyRunning:
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]any{"ok": false, "error": apiError})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": map[string]string{
		"code": "internal_error", "message": err.Error(),
	}})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("Referrer-Policy", "no-referrer")
		headers.Set("X-Frame-Options", "SAMEORIGIN")
		headers.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-src 'self'")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if s.logger != nil && strings.HasPrefix(r.URL.Path, "/api/") {
			s.logger.Printf("%s %s -> %d in %s", r.Method, r.URL.RequestURI(), recorder.status, time.Since(started).Round(time.Millisecond))
		}
	})
}
