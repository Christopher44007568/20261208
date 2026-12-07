package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"snapshotcomparator/internal/snapshot"
)

// Server wires the snapshot store to the JSON HTTP API and the embedded
// static frontend.
type Server struct {
	store *snapshot.Store
	web   fs.FS
	mux   *http.ServeMux
}

func New(store *snapshot.Store, web fs.FS) *Server {
	s := &Server{store: store, web: web, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	versionStamping(s.mux).ServeHTTP(w, r)
}

type errorBody struct {
	Error   string `json:"error"`
	Corrupt bool   `json:"corrupt,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error, corrupt bool) {
	writeJSON(w, status, errorBody{Error: err.Error(), Corrupt: corrupt})
}

func storeErrorStatus(err error) (int, bool) {
	switch {
	case errors.Is(err, snapshot.ErrNotFound):
		return http.StatusNotFound, false
	case errors.Is(err, snapshot.ErrCorrupt):
		// Corrupt snapshots cannot be recovered; the page must explain this
		// instead of pretending the comparison succeeded.
		return http.StatusUnprocessableEntity, true
	default:
		return http.StatusInternalServerError, false
	}
}

// versionStamping computes a hash of every successful response body and
// exposes it as X-Response-Version. The page remembers the last seen version
// and compares it after returning from the background to detect stale state.
func versionStamping(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &hashRecorder{header: http.Header{}, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		for key, values := range rec.header {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		sum := sha256.Sum256(rec.body)
		w.Header().Set("X-Response-Version", hex.EncodeToString(sum[:]))
		w.WriteHeader(rec.status)
		_, _ = w.Write(rec.body)
	})
}

type hashRecorder struct {
	header http.Header
	body   []byte
	status int
}

func (h *hashRecorder) Header() http.Header { return h.header }

func (h *hashRecorder) WriteHeader(status int) {
	h.status = status
}

func (h *hashRecorder) Write(p []byte) (int, error) {
	h.body = append(h.body, p...)
	return len(p), nil
}
