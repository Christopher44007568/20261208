package app

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"download-intent-confirmer/internal/intent"
	"download-intent-confirmer/internal/mockapi"
)

const sessionCookie = "dic_session"

// Server owns the HTTP mux for the confirmer API, the Go mock API and the
// static web UI.
type Server struct {
	Service *Service
	WebDir  string
	Mux     *http.ServeMux
}

func NewServer(svc *Service, webDir string) *Server {
	s := &Server{Service: svc, WebDir: webDir, Mux: http.NewServeMux()}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return loggingMiddleware(s.Mux)
}

func (s *Server) registerRoutes() {
	mux := s.Mux

	// Go mock API (source-request recording + structured error reasons),
	// mounted under the same origin so the UI and backend share it.
	mux.Handle("/mockapi/", mockapi.NewHandler(s.Service.Store))

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "download-intent-confirmer"})
	})
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("GET /api/links", s.handleLinks)
	mux.HandleFunc("POST /api/intents/prepare", s.handlePrepare)
	mux.HandleFunc("GET /api/intents", s.handleListIntents)
	mux.HandleFunc("GET /api/intents/{id}", s.handleGetIntent)
	mux.HandleFunc("POST /api/intents/{id}/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/intents/{id}/concurrent-bump", s.handleConcurrentBump)
	mux.HandleFunc("POST /api/intents/{id}/confirm", s.handleConfirm)
	mux.HandleFunc("POST /api/intents/{id}/cancel", s.handleCancel)
	mux.HandleFunc("GET /api/tasks", s.handleListTasks)
	mux.HandleFunc("GET /api/tasks/{id}", s.handleGetTask)
	mux.HandleFunc("GET /api/tasks/{id}/download", s.handleTaskDownload)
	mux.HandleFunc("GET /api/grants", s.handleListGrants)
	mux.HandleFunc("GET /api/audit", s.handleAudit)

	if s.WebDir != "" {
		// Method-less catch-all so it coexists with the /mockapi/ subtree and
		// the method-specific /api patterns; more specific routes win.
		mux.Handle("/", http.FileServer(http.Dir(s.WebDir)))
	}
}

// resolveSession reads the session id from the X-Session-Id header or the
// session cookie, minting a session cookie (no Expires => browser-session
// scoped) when absent.
func resolveSession(w http.ResponseWriter, r *http.Request) string {
	if sid := r.Header.Get("X-Session-Id"); sid != "" {
		return sid
	}
	if cookie, err := r.Cookie(sessionCookie); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	sid := NewSessionID()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return sid
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAppError(w http.ResponseWriter, appErr *intent.AppError) {
	status := appErr.Status
	if status <= 0 {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"code":    appErr.Code,
		"message": appErr.Message,
		"reason":  appErr.Reason,
		"details": appErr.Details,
	}})
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		writeAppError(w, intent.NewError(intent.CodeBadRequest, "请求 JSON 无效",
			"请求体解析失败："+err.Error(), http.StatusBadRequest))
		return false
	}
	return true
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/mockapi/") {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, recorder.status, time.Since(start).Round(time.Millisecond))
		}
	})
}
