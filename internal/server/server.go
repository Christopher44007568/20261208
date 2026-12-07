package server

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"popovercompat/internal/runner"
	"popovercompat/web"
)

type Checkpoint struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Snapshot  json.RawMessage `json:"snapshot"`
	CreatedAt time.Time       `json:"createdAt"`
}

type checkpointStore struct {
	mu    sync.Mutex
	items []Checkpoint
}

type Server struct {
	runner      *runner.Runner
	logger      *slog.Logger
	checkpoints checkpointStore
	static      fs.FS
}

func New(logger *slog.Logger, static fs.FS) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	if static == nil {
		sub, err := fs.Sub(web.Files, ".")
		if err != nil {
			panic(err)
		}
		static = sub
	}
	s := &Server{runner: runner.New(), logger: logger, static: static}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/test-endpoint", s.handleHealth)
	mux.HandleFunc("POST /api/test-runs", s.handleTestRun)
	mux.HandleFunc("GET /api/test-runs", s.handleTestHistory)
	mux.HandleFunc("POST /api/checkpoints", s.handleCreateCheckpoint)
	mux.HandleFunc("GET /api/checkpoints", s.handleListCheckpoints)
	mux.HandleFunc("POST /api/checkpoints/{id}/restore", s.handleRestoreCheckpoint)
	mux.Handle("/", http.FileServer(http.FS(static)))
	return s.logRequests(mux)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.logger.Info("request",
				"service", runner.Service,
				"version", runner.Version,
				"event", "http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}
	})
}
