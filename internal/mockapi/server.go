package mockapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Server wires the session store to HTTP routes.
type Server struct {
	Store *Store
	Now   func() time.Time
}

// NewServer builds a server with a fresh store.
func NewServer() *Server {
	return &Server{Store: NewStore(), Now: time.Now}
}

// Handler returns the root mux used by the mock API command and tests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/scenarios", s.handleScenarios)
	mux.HandleFunc("/api/sessions/", s.handleSession)
	mux.HandleFunc("/download/", s.handleDownload)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

type scenarioPayload struct {
	Key       string `json:"key"`
	FailTimes int    `json:"failTimes"`
	Status    int    `json:"status"`
	LatencyMS int    `json:"latencyMs"`
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var p scenarioPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, `{"error":"invalid payload"}`, http.StatusBadRequest)
		return
	}
	if p.Key == "" {
		http.Error(w, `{"error":"key is required"}`, http.StatusBadRequest)
		return
	}
	s.Store.SetScenario(p.Key, Scenario{
		FailTimes: p.FailTimes,
		Status:    p.Status,
		Latency:   time.Duration(p.LatencyMS) * time.Millisecond,
	})
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"key":%q,"failTimes":%d}`, p.Key, p.FailTimes)
}

// handleSession serves /api/sessions/{id}/reset and /api/sessions/{id}/stats.
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	session, action := parts[0], parts[1]
	switch action {
	case "reset":
		s.Store.ResetSession(session)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"session":%q,"reset":true}`, session)
	case "stats":
		stats := s.Store.Stats(session)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stats)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/download/")
	if key == "" || strings.Contains(key, "/") {
		http.Error(w, `{"error":"invalid resource key"}`, http.StatusBadRequest)
		return
	}
	session := r.URL.Query().Get("session")
	if session == "" {
		http.Error(w, `{"error":"session query parameter is required"}`,
			http.StatusBadRequest)
		return
	}

	fail, status, sc := s.Store.Acquire(session, key)
	if sc.Latency > 0 {
		time.Sleep(sc.Latency)
	}
	if fail {
		if status == 0 {
			// Simulated transport failure: hijack and close without a response.
			hj, ok := w.(http.Hijacker)
			if ok {
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
					return
				}
			}
			http.Error(w, `{"error":"simulated network failure"}`,
				http.StatusBadGateway)
			return
		}
		w.Header().Set("Retry-After", "0")
		http.Error(w,
			`{"error":"simulated failure","key":"`+key+`"}`, status)
		return
	}

	body := fmt.Sprintf(
		"mock resource %s delivered at %s\n", key,
		s.Now().UTC().Format(time.RFC3339Nano))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("X-Session", session)
	_, _ = w.Write([]byte(body))
}
