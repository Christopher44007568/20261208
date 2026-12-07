package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"svg-sanitizer/internal/sanitizer"
	"svg-sanitizer/internal/storage"
)

const maxUploadBytes = 10 << 20 // 10 MiB

// Server wires the sanitizer and the store to HTTP handlers.
type Server struct {
	store  *storage.FileStore
	mux    *http.ServeMux
	prefix string
}

func NewServer(store *storage.FileStore) *Server {
	s := &Server{store: store, mux: http.NewServeMux(), prefix: "/api"}
	s.routes()
	return s
}

// WithPrefix returns a server whose API routes are mounted under prefix
// (e.g. "" for tests using httptest directly, "/api" in production).
func (s *Server) WithPrefix(prefix string) *Server {
	s.prefix = prefix
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

// envelope is the agreed response contract. Code is machine-readable;
// "not_found" and "service_fault" are always kept distinct.
type envelope struct {
	OK      bool        `json:"ok"`
	Code    string      `json:"code,omitempty"`
	Record  interface{} `json:"record,omitempty"`
	Records interface{} `json:"records,omitempty"`
	Error   string      `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, env envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func writeFault(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusInternalServerError, envelope{
		OK: false, Code: "service_fault",
		Error: "storage backend failure: " + err.Error(),
	})
}

func (s *Server) routes() {
	p := s.prefix
	s.mux.HandleFunc("POST "+p+"/sanitize", s.handleSanitize)
	s.mux.HandleFunc("GET "+p+"/records", s.handleList)
	s.mux.HandleFunc("GET "+p+"/records/{id}", s.handleGet)
	s.mux.HandleFunc("POST "+p+"/records/{id}/confirm", s.handleTransition(storage.StatusConfirmed))
	s.mux.HandleFunc("POST "+p+"/records/{id}/cancel", s.handleTransition(storage.StatusCanceled))
	s.mux.HandleFunc("GET "+p+"/data/raw/{id}", s.handleFile("raw"))
	s.mux.HandleFunc("GET "+p+"/data/clean/{id}", s.handleFile("clean"))
}

type recordView struct {
	ID               string              `json:"id"`
	OriginalName     string              `json:"originalName"`
	ContentHash      string              `json:"contentHash"`
	Size             int                 `json:"size"`
	Status           storage.Status      `json:"status"`
	HasForeignObject bool                `json:"hasForeignObject"`
	RejectReason     string              `json:"rejectReason,omitempty"`
	Findings         []sanitizer.Finding `json:"findings"`
	RawURL           string              `json:"rawUrl"`
	CleanURL         string              `json:"cleanUrl,omitempty"`
	CreatedAt        time.Time           `json:"createdAt"`
	UpdatedAt        time.Time           `json:"updatedAt"`
}

func (s *Server) toView(rec storage.Record) recordView {
	v := recordView{
		ID: rec.ID, OriginalName: rec.OriginalName, ContentHash: rec.ContentHash,
		Size: rec.Size, Status: rec.Status, HasForeignObject: rec.HasForeignObject,
		RejectReason: rec.RejectReason,
		RawURL:       s.prefix + "/data/raw/" + rec.ID,
		CreatedAt:    rec.CreatedAt, UpdatedAt: rec.UpdatedAt,
	}
	if rec.CleanPath != "" {
		v.CleanURL = s.prefix + "/data/clean/" + rec.ID
	}
	if rec.FindingsJSON != "" {
		_ = json.Unmarshal([]byte(rec.FindingsJSON), &v.Findings)
	}
	if v.Findings == nil {
		v.Findings = []sanitizer.Finding{}
	}
	return v
}

func hashID(raw []byte) (full, id string) {
	sum := sha256.Sum256(raw)
	full = hex.EncodeToString(sum[:])
	id = full[:16]
	return full, id
}

func (s *Server) handleSanitize(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, envelope{OK: false, Code: "bad_request",
			Error: "multipart form field 'file' is required"})
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(file)
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, envelope{OK: false,
			Code: "too_large", Error: err.Error()})
		return
	}

	fullHash, id := hashID(raw)
	now := time.Now().UTC()
	rec := storage.Record{
		ID: id, OriginalName: header.Filename, ContentHash: fullHash,
		Size: len(raw), CreatedAt: now, UpdatedAt: now,
	}

	// Re-importing identical content returns the existing record instead of
	// creating a second version; same name with different content gets a new id.
	if existing, err := s.store.Get(id); err == nil {
		writeJSON(w, http.StatusOK, envelope{OK: true, Code: "already_exists",
			Record: s.toView(existing)})
		return
	} else if !errors.Is(err, storage.ErrNotFound) {
		writeFault(w, err)
		return
	}

	rawPath, err := s.store.WriteRaw(id, raw)
	if err != nil {
		writeFault(w, err)
		return
	}
	rec.RawPath = rawPath

	result := sanitizer.Sanitize(raw)
	rec.HasForeignObject = result.HasForeignObject
	if findings, err := json.Marshal(result.Findings); err == nil {
		rec.FindingsJSON = string(findings)
	}

	if result.Rejected {
		rec.Status = storage.StatusRejected
		rec.RejectReason = result.Reason
		if _, err := s.store.Create(rec); err != nil {
			writeFault(w, err)
			return
		}
		writeJSON(w, http.StatusUnprocessableEntity, envelope{
			OK: false, Code: "rejected", Record: s.toView(rec),
			Error: result.Reason})
		return
	}

	cleanPath, err := s.store.WriteClean(id, result.Cleaned)
	if err != nil {
		writeFault(w, err)
		return
	}
	rec.CleanPath = cleanPath
	// Written back but not yet user-confirmed: never mark foreignObject
	// cleaning as successful at this stage.
	rec.Status = storage.StatusSanitized
	created, err := s.store.Create(rec)
	if err != nil {
		writeFault(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, envelope{OK: true, Code: "pending_confirmation",
		Record: s.toView(created)})
}
