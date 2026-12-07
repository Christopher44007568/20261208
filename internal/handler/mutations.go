package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"hiertable/internal/table"
)

func newSessionID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "sess-" + hex.EncodeToString(b[:])
}

func (h *Handler) storeOr404(w http.ResponseWriter, r *http.Request) (*table.Store, bool) {
	store, ok := h.mgr.Get(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "session not found"})
		return nil, false
	}
	return store, true
}

func (h *Handler) move(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	var req table.MoveRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := store.Move(req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type selectionReq struct {
	IDs      []string `json:"ids"`
	Selected bool     `json:"selected"`
}

func (h *Handler) selection(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	var req selectionReq
	if !decode(w, r, &req) {
		return
	}
	if err := store.SetSelection(req.IDs, req.Selected); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": store.Version()})
}

func (h *Handler) batch(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	var items []table.BatchItem
	if !decode(w, r, &items) {
		return
	}
	res, err := store.BatchEdit(items)
	if err != nil {
		writeErr(w, err)
		return
	}
	status := http.StatusOK
	if len(res.Failed) > 0 {
		status = http.StatusMultiStatus // 207: partial failure, failed items kept
	}
	writeJSON(w, status, res)
}

func (h *Handler) undo(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	version, err := store.Undo()
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"version": version})
}

type skipReq struct {
	RecordID string `json:"recordId"`
	Reason   string `json:"reason"`
}

func (h *Handler) skip(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	var req skipReq
	if !decode(w, r, &req) {
		return
	}
	if err := store.Skip(req.RecordID, req.Reason); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": store.Version()})
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	store.Cancel()
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
}

func (h *Handler) resume(w http.ResponseWriter, r *http.Request) {
	store, ok := h.storeOr404(w, r)
	if !ok {
		return
	}
	store.Resume()
	writeJSON(w, http.StatusOK, map[string]bool{"cancelled": false})
}
