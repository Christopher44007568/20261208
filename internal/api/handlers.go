package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"routeconstraint/internal/graph"
	"routeconstraint/internal/store"
)

func (s *Server) handleDiagnose(w http.ResponseWriter, r *http.Request) {
	var req graph.SearchRequest
	if !decode(w, r, &req) {
		return
	}
	candidates := s.Store.DiagnoseFailures(req)
	writeJSON(w, http.StatusOK, map[string]any{
		"candidates": candidates,
		"hash":       s.Store.GraphHash(),
	})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	result, ok := s.Store.VerifyFailure(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "failure candidate not found; run diagnose first")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type draftBody struct {
	Search   graph.SearchRequest `json:"search"`
	Selected int                 `json:"selected"`
	Note     string              `json:"note"`
}

func (s *Server) handlePutDraft(w http.ResponseWriter, r *http.Request) {
	var body draftBody
	if !decode(w, r, &body) {
		return
	}
	saved := s.Store.SaveDraft(store.Draft{
		ObjectID: r.PathValue("objectId"),
		Search:   body.Search,
		Selected: body.Selected,
		Note:     body.Note,
	})
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetDraft(w http.ResponseWriter, r *http.Request) {
	d, ok := s.Store.GetDraft(r.PathValue("objectId"))
	if !ok {
		writeError(w, http.StatusNotFound, "no draft for this object")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleListDrafts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"drafts": s.Store.ListDrafts()})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// logging 是一个最小请求日志中间件。
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
