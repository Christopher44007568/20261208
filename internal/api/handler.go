// Package api wires the simulation core to HTTP and optionally serves the
// static experiment bench.
package api

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"storagebench/internal/sim"
)

// Server holds the simulator and HTTP routes.
type Server struct {
	Sim     *sim.Sim
	WebDir  string
	Handler http.Handler
}

// New builds the router. When webDir is non-empty and exists, the bench UI is
// served at / alongside the API (same-origin default for the frontend).
func New(s *sim.Sim, webDir string) *Server {
	srv := &Server{Sim: s, WebDir: webDir}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", srv.handleHealth)
	mux.HandleFunc("GET /api/sim/state", srv.handleState)
	mux.HandleFunc("POST /api/sim/write", srv.handleWrite)
	mux.HandleFunc("POST /api/faults", srv.handleConfigureFault)
	mux.HandleFunc("DELETE /api/faults", srv.handleClearFaults)
	mux.HandleFunc("POST /api/experiment/reset", srv.handleReset)

	if webDir != "" {
		if info, err := os.Stat(webDir); err == nil && info.IsDir() {
			fs := http.FileServer(http.Dir(webDir))
			mux.Handle("GET /", fs)
			log.Printf("storage-bench: serving web UI from %s", webDir)
		} else {
			log.Printf("storage-bench: web dir %q not found, API only", webDir)
		}
	}

	srv.Handler = cors(mux)
	return srv
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": map[string]string{"code": code, "message": message},
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"service":    "storage-bench-sim",
		"version":    "1.0.0",
		"serverTime": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"stats":      s.Sim.Snapshot().Stats,
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Sim.Snapshot())
}

func (s *Server) handleWrite(w http.ResponseWriter, r *http.Request) {
	var req sim.WriteRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体不是合法 JSON："+err.Error())
		return
	}
	if req.Key == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "缺少 key")
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = r.Header.Get("Idempotency-Key")
	}
	res := s.Sim.Write(req)
	if !res.OK {
		status := res.HTTPStatus
		if status == 0 {
			status = http.StatusBadGateway
		}
		writeError(w, status, res.Code, res.Message)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleConfigureFault(w http.ResponseWriter, r *http.Request) {
	var f sim.Fault
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := dec.Decode(&f); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "故障配置不是合法 JSON："+err.Error())
		return
	}
	switch f.Mode {
	case sim.ModeOK, sim.ModeTimeoutOnce, sim.ModeTimeoutAlways, sim.ModeFlaky503,
		sim.ModeQuota, sim.ModePrivacy, sim.ModeError:
	default:
		writeError(w, http.StatusBadRequest, "UNKNOWN_FAULT_MODE", "未知故障模式："+f.Mode)
		return
	}
	cfg := s.Sim.ConfigureFault(f)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "faults": cfg})
}

func (s *Server) handleClearFaults(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	cfg := s.Sim.ClearFaults(key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "faults": cfg})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	state := s.Sim.Reset()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": state})
}

// WebPath returns the absolute web directory when it exists (helper for main).
func WebPath(dir string) string {
	if dir == "" {
		return ""
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return dir
}
