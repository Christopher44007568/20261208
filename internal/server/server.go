package server

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"cfeditor/internal/engine"
	"cfeditor/internal/model"
	"cfeditor/internal/store"
)

const maxRecords = 500

// Server wires the store, audit log and HTTP routes together.
type Server struct {
	store   *store.Store
	mu      sync.Mutex
	records []model.Record
	seq     int
	static  http.Handler
}

func New(webDir string) *Server {
	return &Server{
		store:  store.New(),
		static: http.FileServer(http.Dir(webDir)),
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/graph", s.handleGraph)
	mux.HandleFunc("POST /api/transactions", s.handleTransaction)
	mux.HandleFunc("POST /api/undo", s.handleUndo)
	mux.HandleFunc("GET /api/diagnostics", s.handleDiagnostics)
	mux.HandleFunc("POST /api/run", s.handleRun)
	mux.HandleFunc("GET /api/records", s.handleRecords)
	mux.HandleFunc("GET /", s.handleStatic)
	return s.audit(mux)
}

type auditWriter struct {
	http.ResponseWriter
	status int
	meta   map[string]string
}

func (w *auditWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *auditWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// audit appends one record per HTTP call, preserving call order.
func (s *Server) audit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		aw := &auditWriter{ResponseWriter: w, meta: map[string]string{}}
		next.ServeHTTP(aw, r)
		s.mu.Lock()
		s.seq++
		rec := model.Record{
			Seq:      s.seq,
			Time:     start.UTC().Format(time.RFC3339Nano),
			Method:   r.Method,
			Path:     r.URL.Path,
			Status:   aw.status,
			Duration: time.Since(start).String(),
			Metadata: aw.meta,
		}
		if len(aw.meta) == 0 {
			rec.Metadata = nil
		}
		s.records = append(s.records, rec)
		if len(s.records) > maxRecords {
			s.records = s.records[len(s.records)-maxRecords:]
		}
		s.mu.Unlock()
	})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Graph())
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"diagnostics": engine.Validate(s.store.Graph()),
	})
}

func (s *Server) handleTransaction(w http.ResponseWriter, r *http.Request) {
	var req model.TxRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	resp := s.store.Apply(req)
	if aw, ok := w.(*auditWriter); ok {
		aw.meta["txId"] = resp.TxID
		aw.meta["committed"] = boolStr(resp.Committed)
		aw.meta["ops"] = intStr(len(req.Ops))
		aw.meta["diffs"] = intStr(len(resp.Diffs))
	}
	status := http.StatusOK
	if !resp.Committed {
		status = http.StatusConflict
	}
	writeJSON(w, status, resp)
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	g, txID, err := s.store.Undo()
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if aw, ok := w.(*auditWriter); ok {
		aw.meta["restoredTx"] = txID
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"restoredTx": txID,
		"graph":      g,
		"canUndo":    s.store.CanUndo(),
	})
}

type runRequest struct {
	StartNode string `json:"startNode"`
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	result := engine.Run(s.store.Graph(), req.StartNode)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	out := make([]model.Record, len(s.records))
	copy(out, s.records)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"records": out,
		"count":   len(out),
		"order":   "call-order ascending",
	})
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		r.URL.Path = "/index.html"
	}
	s.static.ServeHTTP(w, r)
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func intStr(n int) string {
	return strconv.Itoa(n)
}
