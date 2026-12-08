package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fpdebug/internal/analyzer"
	"fpdebug/internal/diff"
	"fpdebug/internal/model"
	"fpdebug/internal/store"
)

// Server wires the pure analyzer, the replay store and the diff engine.
type Server struct {
	store    *store.Store
	mux      *http.ServeMux
	maxBytes int64
}

func New(records *store.Store, staticDir string) *Server {
	s := &Server{store: records, maxBytes: 8 << 20}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/focus/analyze", s.handleAnalyze)
	mux.HandleFunc("GET /api/focus/replay", s.handleReplay)
	mux.HandleFunc("GET /api/focus/records", s.handleRecords)
	mux.HandleFunc("POST /api/focus/diff", s.handleDiff)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "fpdebug"})
	})
	if staticDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(staticDir)))
	}
	s.mux = mux
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req model.AnalyzeRequest
	if err := decodeBody(r, s.maxBytes, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.RequestID == "" {
		writeError(w, http.StatusBadRequest, "requestId is required")
		return
	}
	response := analyzer.Analyze(req)
	body, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	recordID := s.store.Save(req.RequestID, req.BatchID, req.MutationLabel, body)
	// Inject the record id without disturbing determinism: it is stored
	// separately and echoed via header, while replay returns the exact bytes.
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Fpdebug-Record-Id", recordID)
	w.Header().Set("X-Fpdebug-Request-Id", req.RequestID)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	recordID := r.URL.Query().Get("recordId")
	requestID := r.URL.Query().Get("requestId")
	var (
		rec *store.Record
		err error
	)
	switch {
	case recordID != "":
		rec, err = s.store.Get(recordID)
	case requestID != "":
		rec, err = s.store.GetByRequestID(requestID)
	default:
		writeError(w, http.StatusBadRequest, "recordId or requestId is required")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "record not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Fpdebug-Record-Id", rec.ID)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rec.Body)
}

func (s *Server) handleRecords(w http.ResponseWriter, _ *http.Request) {
	records := s.store.List()
	items := make([]map[string]string, 0, len(records))
	for _, rec := range records {
		items = append(items, map[string]string{
			"recordId": rec.ID, "requestId": rec.RequestID,
			"batchId": rec.BatchID, "label": rec.Label,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "records": items})
}

type diffRequest struct {
	Name    string `json:"name"`
	RecordA string `json:"recordA"`
	RecordB string `json:"recordB"`
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	var in diffRequest
	if err := decodeBody(r, s.maxBytes, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	recA, err := s.store.Get(in.RecordA)
	if err != nil {
		writeError(w, http.StatusNotFound, "recordA not found")
		return
	}
	recB, err := s.store.Get(in.RecordB)
	if err != nil {
		writeError(w, http.StatusNotFound, "recordB not found")
		return
	}
	var a, b model.AnalyzeResponse
	if err := json.Unmarshal(recA.Body, &a); err != nil {
		writeError(w, http.StatusInternalServerError, "recordA corrupt: "+err.Error())
		return
	}
	if err := json.Unmarshal(recB.Body, &b); err != nil {
		writeError(w, http.StatusInternalServerError, "recordB corrupt: "+err.Error())
		return
	}
	a.RecordID = recA.ID
	b.RecordID = recB.ID
	report := diff.Compare(in.Name, a, b)
	writeJSON(w, http.StatusOK, report)
}

func decodeBody(r *http.Request, maxBytes int64, target any) error {
	defer r.Body.Close()
	limited := io.LimitReader(r.Body, maxBytes)
	decoder := json.NewDecoder(limited)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
