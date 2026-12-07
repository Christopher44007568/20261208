package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"bidi-punct/internal/bidi"
)

const maxBody = 2 << 20

type Server struct {
	mux *http.ServeMux
}

func New() http.Handler {
	s := &Server{mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /api/v1/records", s.recordKeys)
	s.mux.HandleFunc("GET /api/v1/records/{key}", s.records)
	s.mux.HandleFunc("POST /api/v1/rules/apply", s.apply)
	s.mux.HandleFunc("POST /api/v1/rules/undo", s.undo)
	s.mux.HandleFunc("GET /", s.static)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "bidi-punctuation-ruler",
	})
}

func (s *Server) apply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text  string    `json:"text"`
		Start int       `json:"start"`
		End   int       `json:"end"`
		Rule  bidi.Rule `json:"rule"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := bidi.Apply(req.Text, req.Start, req.End, req.Rule)
	if err != nil {
		status := http.StatusUnprocessableEntity
		if errors.Is(err, bidi.ErrSelection) || errors.Is(err, bidi.ErrRule) || errors.Is(err, bidi.ErrDirection) {
			status = http.StatusBadRequest
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"text":         result.Text,
		"copyText":     result.CopyText,
		"added":        result.Added,
		"skipped":      nonNilSpans(result.Skipped),
		"undo":         result.Undo,
		"controlCount": bidi.CountControls(result.Text),
	})
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string          `json:"text"`
		Undo bidi.UndoRecord `json:"undo"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	restored, err := bidi.Revert(req.Text, req.Undo)
	if err != nil {
		status := http.StatusConflict
		if errors.Is(err, bidi.ErrUndoStale) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"text":         restored,
		"copyText":     bidi.StripControls(restored),
		"restored":     true,
		"controlCount": bidi.CountControls(restored),
	})
}

func (s *Server) records(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" {
		writeError(w, http.StatusBadRequest, errors.New("business key is required"))
		return
	}

	attempt := queryInt(r, "attempt", 1)
	failAttempts := queryInt(r, "failAttempts", 0)
	if r.URL.Query().Get("fail") == "1" || attempt < failAttempts {
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error":   "mock upstream temporarily unavailable",
			"retry":   true,
			"attempt": attempt,
		})
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Mock-Source", "local")
	writeJSON(w, http.StatusOK, MockRecords(key))
}

func (s *Server) recordKeys(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"keys":   []string{"bidi-punctuation", "mixed-samples", "rule-presets"},
		"source": "local-mock",
	})
}

func nonNilSpans(spans []bidi.Span) []bidi.Span {
	if spans == nil {
		return []bidi.Span{}
	}
	return spans
}

func queryInt(r *http.Request, name string, fallback int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{
		"error": err.Error(),
		"code":  status,
	})
}
