package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Christopher44007568/20261208/internal/i18n"
)

// Server exposes the mock translation API. Every data response is delayed
// (mock latency) and carries an X-Version header so clients can do
// conditional polling with If-None-Match / 304.
type Server struct {
	store  *i18n.Store
	delay  time.Duration
	mux    *http.ServeMux
	caches map[string]*i18n.ExplainCache
}

func New(store *i18n.Store, delay time.Duration) *Server {
	s := &Server{
		store:  store,
		delay:  delay,
		mux:    http.NewServeMux(),
		caches: map[string]*i18n.ExplainCache{},
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/state", s.handleState)
	s.mux.HandleFunc("/api/explain", s.handleExplain)
	s.mux.HandleFunc("/api/versions", s.handleVersions)
	s.mux.HandleFunc("/api/diff", s.handleDiff)
	s.mux.HandleFunc("/api/patch", s.handlePatch)
	s.mux.HandleFunc("/api/health", s.handleHealth)
}

// mockLatency simulates a slow mock backend.
func (s *Server) mockLatency() {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
}

func (s *Server) writeJSON(w http.ResponseWriter, r *http.Request, status int, body any) {
	s.mockLatency()
	etag := fmt.Sprintf("\"v%d\"", s.store.Version())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Version", strconv.Itoa(s.store.Version()))
	w.Header().Set("ETag", etag)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// notModified answers 304 when the client already has the current version.
func (s *Server) notModified(w http.ResponseWriter) {
	s.mockLatency()
	etag := fmt.Sprintf("\"v%d\"", s.store.Version())
	w.Header().Set("X-Version", strconv.Itoa(s.store.Version()))
	w.Header().Set("ETag", etag)
	w.WriteHeader(http.StatusNotModified)
}

func (s *Server) clientIsCurrent(r *http.Request) bool {
	etag := fmt.Sprintf("\"v%d\"", s.store.Version())
	if match := r.Header.Get("If-None-Match"); match != "" && match == etag {
		return true
	}
	if v := r.URL.Query().Get("version"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n == s.store.Version() {
			return true
		}
	}
	return false
}

func requestedLocale(r *http.Request, fallback string) string {
	if loc := r.URL.Query().Get("locale"); loc != "" {
		return loc
	}
	if loc := r.Header.Get("X-Locale"); loc != "" {
		return loc
	}
	return fallback
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.store.Version(),
		"delay":   s.delay.String(),
	})
}

// handleState returns the full catalog snapshot.
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	if s.clientIsCurrent(r) {
		s.notModified(w)
		return
	}
	s.writeJSON(w, r, http.StatusOK, s.store.Current())
}

// handleExplain returns fallback explanations. With ?key= only that key is
// explained; without it, the cached full list is returned. The cache uses
// incremental recomputation after patches, never a blind full refresh.
func (s *Server) handleExplain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	locale := requestedLocale(r, s.store.DefaultLocale())

	if key := r.URL.Query().Get("key"); key != "" {
		exp := i18n.Explain(s.store.Current().Catalog, s.store.DefaultLocale(), locale, key)
		s.writeJSON(w, r, http.StatusOK, exp)
		return
	}

	if s.clientIsCurrent(r) {
		s.notModified(w)
		return
	}

	cache := s.cacheFor(locale)
	snap := s.store.Current()
	if !cache.Initialized() {
		cache.FullRefresh(snap.Catalog)
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"version":      snap.Version,
		"locale":       locale,
		"explanations": cache.List(),
		"stats":        cache.Stats(),
	})
}

func (s *Server) cacheFor(locale string) *i18n.ExplainCache {
	cache, ok := s.caches[locale]
	if !ok {
		cache = i18n.NewExplainCache(s.store.DefaultLocale(), locale)
		s.caches[locale] = cache
	}
	return cache
}

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"versions": s.store.History()})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	from, err1 := strconv.Atoi(r.URL.Query().Get("from"))
	to, err2 := strconv.Atoi(r.URL.Query().Get("to"))
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "from and to version numbers are required")
		return
	}
	diff, ok := s.store.Diff(from, to)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown version in range")
		return
	}
	s.writeJSON(w, r, http.StatusOK, diff)
}

func (s *Server) handlePatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "POST/PATCH only")
		return
	}
	var op i18n.PatchOp
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if strings.TrimSpace(op.Locale) == "" || strings.TrimSpace(op.Key) == "" {
		writeError(w, http.StatusBadRequest, "locale and key are required")
		return
	}
	locale := requestedLocale(r, s.store.DefaultLocale())
	result := s.store.Patch(op, locale)

	// Incrementally update the explanation cache for the active locale only.
	cache := s.cacheFor(locale)
	cache.Recompute(s.store.Current().Catalog, result.AffectedKeys)

	// Re-explain the touched key so the client can patch a single row.
	row := i18n.Explain(s.store.Current().Catalog, s.store.DefaultLocale(), locale, op.Key)
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"patch":   result,
		"row":     row,
		"stats":   cache.Stats(),
		"catalog": s.store.Current().Catalog,
	})
}
