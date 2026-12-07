// Package api exposes the local "regional phone input formatter" HTTP API.
// The interface can be forced into online, offline or timeout behaviour so
// the widget can exercise every failure path locally.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"phoneinput/internal/engine"
	"phoneinput/internal/rules"
)

const modeHeader = "X-Formatter-Mode"

// Mode enumerates the three interface states.
const (
	ModeOnline  = "online"
	ModeOffline = "offline"
	ModeTimeout = "timeout"
)

// simulatedLatency is how long a "timeout" response blocks before it would
// answer. Real clients abort long before it elapses.
var simulatedLatency = 200 * time.Millisecond

// Server holds the mutable interface mode.
type Server struct {
	mu   sync.RWMutex
	mode string
}

func NewServer() *Server { return &Server{mode: ModeOnline} }

func (s *Server) currentMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mode
}

func validMode(m string) bool {
	return m == ModeOnline || m == ModeOffline || m == ModeTimeout
}

// Handler wires every API route onto the given mux.
func (s *Server) Handler(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/regions", s.handleRegions)
	mux.HandleFunc("POST /api/mode", s.handleMode)
	mux.HandleFunc("POST /api/format", s.handleFormat)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"mode": s.currentMode()})
}

func (s *Server) handleRegions(w http.ResponseWriter, _ *http.Request) {
	type entry struct {
		Rule rules.Rule `json:"rule"`
		OK   bool       `json:"known"`
	}
	out := make([]entry, 0, len(rules.Regions()))
	for _, region := range rules.Regions() {
		r, ok := rules.Lookup(region)
		out = append(out, entry{Rule: r, OK: ok})
	}
	writeJSON(w, http.StatusOK, map[string]any{"regions": out})
}

func (s *Server) handleMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !validMode(body.Mode) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mode must be online, offline or timeout"})
		return
	}
	s.mu.Lock()
	s.mode = body.Mode
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"mode": body.Mode})
}

func (s *Server) resolveMode(r *http.Request) string {
	if m := r.Header.Get(modeHeader); validMode(m) {
		return m
	}
	return s.currentMode()
}

func (s *Server) handleFormat(w http.ResponseWriter, r *http.Request) {
	mode := s.resolveMode(r)
	switch mode {
	case ModeOffline:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "formatter offline"})
		return
	case ModeTimeout:
		// Block until the simulated latency passes or the client cancels.
		select {
		case <-r.Context().Done():
			writeJSON(w, 499, map[string]string{"error": "client canceled"})
			return
		case <-time.After(simulatedLatency):
		}
	}

	var req engine.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	req.Source = engine.SanitizeSource(req.Source)
	writeJSON(w, http.StatusOK, engine.Format(req))
}

// ErrOffline is returned by client helpers when the API answers 503.
var ErrOffline = errors.New("formatter interface is offline")
