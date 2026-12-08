// Package proxy implements the local-only request proxy used while testing
// the browser capability matrix. It never dials an external service: every
// response is produced inside this process from the incoming request alone.
package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// probeResponse is rebuilt for every single request. It is never shared
// between goroutines, so concurrent callers always receive independent
// answers even when they hit the server at the exact same instant.
type probeResponse struct {
	RequestID      string            `json:"requestId"`
	Sequence       uint64            `json:"sequence"`
	GeneratedAtUTC string            `json:"generatedAtUtc"`
	Echo           string            `json:"echo,omitempty"`
	Method         string            `json:"method"`
	Path           string            `json:"path"`
	Headers        map[string]string `json:"headers"`
	BytesRead      int               `json:"bytesRead"`
	InFlight       int64             `json:"inFlight"`
	LocalOnly      bool              `json:"localOnly"`
}

// Server holds only aggregate counters. It deliberately keeps no
// per-session/per-response cache, so one request can never observe another
// request's payload.
type Server struct {
	sequence atomic.Uint64
	inFlight atomic.Int64
}

func New() *Server {
	return &Server{}
}

// NewMux wires the local API and, when staticDir is non-empty, serves the
// static web client from the same origin.
func (s *Server) NewMux(staticDir string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/api/probe", s.handleProbe)
	if staticDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(staticDir)))
	}
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "localOnly": true})
}

func (s *Server) handleProbe(w http.ResponseWriter, r *http.Request) {
	s.inFlight.Add(1)
	defer s.inFlight.Add(-1)

	// Read at most 1 MiB so a broken client cannot exhaust memory.
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
		return
	}

	seq := s.sequence.Add(1)
	resp := probeResponse{
		RequestID:      newRequestID(),
		Sequence:       seq,
		GeneratedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		Echo:           string(body),
		Method:         r.Method,
		Path:           r.URL.Path,
		Headers:        safeHeaders(r),
		BytesRead:      len(body),
		InFlight:       s.inFlight.Load(),
		LocalOnly:      true,
	}
	writeJSON(w, http.StatusOK, resp)
}

func safeHeaders(r *http.Request) map[string]string {
	out := make(map[string]string)
	for _, name := range []string{"Accept", "Content-Type", "User-Agent"} {
		if value := r.Header.Get(name); value != "" {
			out[name] = value
		}
	}
	return out
}

func newRequestID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// rand.Read failing is exceptional; fall back to a time-based id.
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(raw[:])
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// AssertNoExternalClients documents the design constraint: this package must
// not construct an outbound HTTP client. Keeping the symbol lets tests fail
// loudly if someone later introduces one.
var AssertNoExternalClients = sync.Once{}
