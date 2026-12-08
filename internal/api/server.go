// Package api implements the local JSON API and static hosting for the
// CSS cascade conflict checker.
package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"

	"cascadechecker/internal/cascade"
)

// AnalyzeRequest is the POST /api/analyze body.
type AnalyzeRequest struct {
	CSS        string                   `json:"css"`
	Resources  map[string]bool          `json:"resources"`
	Background *cascade.BackgroundEvent `json:"background"`
	SelectedID string                   `json:"selectedId"`
	Epoch      int                      `json:"epoch"`
	RequestID  string                   `json:"requestId"`
}

// DiffSide is one side of a round-to-round diff.
type DiffSide struct {
	CSS        string                   `json:"css"`
	Resources  map[string]bool          `json:"resources"`
	Background *cascade.BackgroundEvent `json:"background"`
}

// DiffRequest is the POST /api/diff body (second-round difference localization).
type DiffRequest struct {
	From *DiffSide `json:"from"`
	To   *DiffSide `json:"to"`
}

// Server wires the analyzer, diagnostic cache and static assets.
type Server struct {
	scene    *cascade.Scene
	cache    *cascade.DiagnosticCache
	baseline *cascade.Report
	web      fs.FS

	mu       sync.Mutex
	sequence int
	mux      *http.ServeMux
}

// NewServer constructs the API server.
func NewServer(scene *cascade.Scene, webFS fs.FS) *Server {
	s := &Server{
		scene:    scene,
		cache:    cascade.NewDiagnosticCache(),
		baseline: cascade.Baseline(scene),
		web:      webFS,
		mux:      http.NewServeMux(),
	}
	s.baseline.Affected = &cascade.Affected{Basis: "baseline-seed", Elements: []cascade.AffectedElement{}}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/scene", s.handleScene)
	s.mux.HandleFunc("POST /api/analyze", s.handleAnalyze)
	s.mux.HandleFunc("POST /api/reset", s.handleReset)
	s.mux.HandleFunc("POST /api/diff", s.handleDiff)
	if s.web != nil {
		s.mux.Handle("GET /", http.FileServerFS(s.web))
	}
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": map[string]string{"code": code, "message": msg}})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体 JSON 解析失败: "+err.Error())
		return false
	}
	return true
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": "css-cascade-conflict-checker",
		"version": "1.0.0", "time": time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleScene(w http.ResponseWriter, _ *http.Request) {
	base := *s.baseline
	base.Cache = cascade.CacheInfo{Key: "", Hit: false, Entries: 0, Hits: 0, Misses: 0}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"scene":  s.scene,
		"report": &base,
	})
}

func cacheKey(req *AnalyzeRequest) string {
	b, _ := json.Marshal(struct {
		CSS       string                   `json:"css"`
		Resources map[string]bool          `json:"resources"`
		BG        *cascade.BackgroundEvent `json:"bg"`
	}{req.CSS, req.Resources, req.Background})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}

func (s *Server) nextSequence() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	return s.sequence
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req AnalyzeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	key := cacheKey(&req)
	seq := s.nextSequence()

	if cached, ok := s.cache.Get(key); ok {
		cp := *cached
		entries, hits, misses := s.cache.Stats()
		cp.Sequence = seq
		cp.SelectedID = req.SelectedID
		cp.Cache = cascade.CacheInfo{Key: key, Hit: true, Entries: entries, Hits: hits, Misses: misses}
		writeJSON(w, http.StatusOK, cp)
		return
	}

	rep := cascade.RunCore(s.scene, cascade.Input{
		CSS:        req.CSS,
		Resources:  req.Resources,
		Background: req.Background,
		SelectedID: req.SelectedID,
		Sequence:   seq,
	})
	rep.Affected = cascade.DiffReports(s.baseline, rep)
	if req.Background != nil {
		rep.Boundary = cascade.BuildBoundary(s.scene, req.Background, rep)
		entered := []string{}
		for _, cf := range append(append([]*cascade.Conflict{}, rep.Conflicts...), rep.Suppressed...) {
			if cf.Background {
				entered = append(entered, cf.ID)
			}
		}
		rep.Background = &cascade.BackgroundState{
			Event: *req.Background, AppliedCSS: rep.PreviewCSS, EnteredConflicts: entered,
		}
	}
	s.cache.Put(key, rep)
	entries, hits, misses := s.cache.Stats()
	rep.Cache = cascade.CacheInfo{Key: key, Hit: false, Entries: entries, Hits: hits, Misses: misses}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	entries, hits, misses := s.cache.Clear()
	seq := s.nextSequence()
	base := *s.baseline
	base.Sequence = seq
	base.SelectedID = s.scene.DefaultSelected
	base.Cache = cascade.CacheInfo{Key: "", Hit: false, Entries: 0, Hits: 0, Misses: 0}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"message":      "已恢复原始样式，诊断缓存已清空",
		"cacheCleared": map[string]int{"entries": entries, "hits": hits, "misses": misses},
		"scene":        s.scene,
		"report":       &base,
	})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	var req DiffRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.From == nil || req.To == nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "diff 需要 from 与 to 两侧输入")
		return
	}
	from := cascade.RunCore(s.scene, cascade.Input{
		CSS: req.From.CSS, Resources: req.From.Resources, Background: req.From.Background,
	})
	to := cascade.RunCore(s.scene, cascade.Input{
		CSS: req.To.CSS, Resources: req.To.Resources, Background: req.To.Background,
	})
	aff := cascade.DiffReports(from, to)
	var boundary *cascade.Boundary
	if req.To.Background != nil {
		boundary = cascade.BuildBoundary(s.scene, req.To.Background, to)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"affected": aff,
		"boundary": boundary,
		"fromHash": from.CSSHash,
		"toHash":   to.CSSHash,
	})
}

// loggingMiddleware logs one line per request.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rw.status, time.Since(start).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Logging returns the logging middleware wrapping h.
func Logging(h http.Handler) http.Handler { return loggingMiddleware(h) }
