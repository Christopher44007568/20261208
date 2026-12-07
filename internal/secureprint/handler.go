package secureprint

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Envelope is the uniform API response. Status is always explicit so an
// empty result (EMPTY) is distinguishable from success (OK) and from
// concurrency conflicts (CONFLICT).
type Envelope struct {
	Status  string      `json:"status"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type Handler struct {
	Store *Store
}

func NewHandler(store *Store) *Handler {
	return &Handler{Store: store}
}

func writeJSON(w http.ResponseWriter, code int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(env)
}

type orchestrateRequest struct {
	DocumentID string       `json:"documentId"`
	Policy     PolicyConfig `json:"policy"`
}

type previewData struct {
	Version  string      `json:"version"`
	Revision int64       `json:"revision"`
	Pages    []PrintPage `json:"pages"`
	Manifest *Manifest   `json:"manifest"`
}

// HandleOrchestrate builds a filtered, sanitized, paginated snapshot.
func (h *Handler) HandleOrchestrate(w http.ResponseWriter, r *http.Request) {
	var req orchestrateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, Envelope{Status: StatusInvalid, Message: "invalid JSON body"})
		return
	}
	doc, err := h.Store.GetDocument(req.DocumentID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, Envelope{Status: StatusInvalid, Message: "document not found"})
		return
	}
	snap, status := Orchestrate(doc, req.Policy)
	if status == StatusEmpty {
		writeJSON(w, http.StatusOK, Envelope{
			Status:  StatusEmpty,
			Message: "no printable pages after applying the filter policy",
		})
		return
	}
	h.Store.PutSnapshot(snap)
	writeJSON(w, http.StatusOK, Envelope{
		Status: StatusOK,
		Data: previewData{
			Version:  snap.Version,
			Revision: snap.Document.Revision,
			Pages:    snap.PublicView(),
			Manifest: snap.Manifest,
		},
	})
}

// HandleVerify confirms the document revision is unchanged before printing.
func (h *Handler) HandleVerify(w http.ResponseWriter, r *http.Request) {
	version := strings.TrimPrefix(r.URL.Path, "/api/print/")
	version = strings.TrimSuffix(version, "/verify")
	snap, err := h.Store.GetSnapshot(version)
	if err != nil {
		writeJSON(w, http.StatusNotFound, Envelope{Status: StatusInvalid, Message: "snapshot not found"})
		return
	}
	current, _ := h.Store.GetDocument(snap.Document.ID)
	if err := snap.Verify(current); err != nil {
		conflict := err.(*ConflictError)
		writeJSON(w, http.StatusConflict, Envelope{
			Status:  StatusConflict,
			Message: conflict.Error(),
			Data:    map[string]int64{"expected": conflict.ExpectedRevision, "actual": conflict.ActualRevision},
		})
		return
	}
	writeJSON(w, http.StatusOK, Envelope{Status: StatusOK, Message: "revision unchanged, ready to print"})
}

type restoreRequest struct {
	Version string `json:"version"`
}

// HandleDocument returns the complete, unfiltered document for the screen
// view. Sensitive data stays on the user's own screen and never enters the
// sanitized print payload.
func (h *Handler) HandleDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := h.Store.GetDocument(r.URL.Query().Get("documentId"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, Envelope{Status: StatusInvalid, Message: "document not found"})
		return
	}
	writeJSON(w, http.StatusOK, Envelope{Status: StatusOK, Data: doc})
}

// HandleRestore returns the complete, unfiltered document retained by the
// snapshot so the screen data can be recovered after secure filtering.
func (h *Handler) HandleRestore(w http.ResponseWriter, r *http.Request) {
	var req restoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, Envelope{Status: StatusInvalid, Message: "invalid JSON body"})
		return
	}
	snap, err := h.Store.GetSnapshot(req.Version)
	if err != nil {
		writeJSON(w, http.StatusNotFound, Envelope{Status: StatusInvalid, Message: "snapshot not found"})
		return
	}
	writeJSON(w, http.StatusOK, Envelope{Status: StatusOK, Data: snap.Document})
}

// HandleBump simulates a concurrent modification by another user.
func (h *Handler) HandleBump(w http.ResponseWriter, r *http.Request) {
	docID := r.URL.Query().Get("documentId")
	if err := h.Store.BumpRevision(docID); err != nil {
		writeJSON(w, http.StatusNotFound, Envelope{Status: StatusInvalid, Message: err.Error()})
		return
	}
	doc, _ := h.Store.GetDocument(docID)
	writeJSON(w, http.StatusOK, Envelope{Status: StatusOK, Data: map[string]int64{"revision": doc.Revision}})
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/orchestrate", h.HandleOrchestrate)
	mux.HandleFunc("/api/print/", h.HandleVerify)
	mux.HandleFunc("/api/restore", h.HandleRestore)
	mux.HandleFunc("/api/document", h.HandleDocument)
	mux.HandleFunc("/api/dev/bump", h.HandleBump)
	mux.Handle("/", http.FileServer(http.Dir("web")))
	return mux
}
