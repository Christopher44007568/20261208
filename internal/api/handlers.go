package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"blockworkbench/internal/blocks"
)

// Handler holds dependencies for every block-editor endpoint.
type Handler struct {
	Store *blocks.Store
}

type moveRequest struct {
	BlockID  string `json:"blockId"`
	TargetID string `json:"targetId"`
	Position string `json:"position"`
}

type convertRequest struct {
	IDs    []string `json:"ids"`
	ToType string   `json:"toType"`
}

type idRequest struct {
	ID string `json:"id"`
}

func newTraceID() string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	return "tr-" + hex.EncodeToString(raw)
}

func decode(w http.ResponseWriter, r *http.Request, dst interface{}, traceID string) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request body could not be decoded: "+err.Error(), traceID)
		return false
	}
	return true
}

// GetDocument serves the full document; ?q= and &type= filter root blocks.
func (h *Handler) GetDocument(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	q := r.URL.Query().Get("q")
	typeFilter := r.URL.Query().Get("type")

	if typeFilter != "" && !blocks.ValidTypes[typeFilter] {
		writeError(w, http.StatusBadRequest, "invalid_filter", "unknown block type in filter: "+typeFilter, traceID)
		return
	}

	if q == "" && typeFilter == "" {
		doc, pending := h.Store.Snapshot()
		doc.PendingIDs = pendingIDs(pending)
		writeOK(w, doc, len(doc.Blocks), traceID)
		return
	}

	matched, doc := h.Store.Filtered(q, typeFilter)
	doc.PendingIDs = pendingIDs(h.Store.Pending())
	payload := map[string]interface{}{
		"blocks":     matched,
		"order":      rootIDs(matched),
		"refs":       doc.Refs,
		"pendingIds": doc.PendingIDs,
		"filter":     map[string]string{"q": q, "type": typeFilter},
	}
	// Zero matches is a successful empty state, distinct from an error.
	writeOK(w, payload, len(matched), traceID)
}

// MoveBlock relocates one block and its whole subtree.
func (h *Handler) MoveBlock(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	var req moveRequest
	if !decode(w, r, &req, traceID) {
		return
	}
	if strings.TrimSpace(req.BlockID) == "" || strings.TrimSpace(req.TargetID) == "" {
		writeError(w, http.StatusBadRequest, "missing_target", "blockId and targetId are required", traceID)
		return
	}
	if err := h.Store.Move(req.BlockID, req.TargetID, req.Position); err != nil {
		writeError(w, http.StatusConflict, "move_rejected", err.Error(), traceID)
		return
	}
	doc, pending := h.Store.Snapshot()
	doc.PendingIDs = pendingIDs(pending)
	writeOK(w, doc, len(doc.Blocks), traceID)
}

// ConvertBlocks applies a batch type change while preserving block identity.
func (h *Handler) ConvertBlocks(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	var req convertRequest
	if !decode(w, r, &req, traceID) {
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "empty_selection", "ids must contain at least one block", traceID)
		return
	}
	result := h.Store.Convert(req.IDs, req.ToType)
	if len(result.CompletedIDs) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "convert_failed",
			"no blocks were converted; see notCompleted", traceID)
		return
	}
	payload := map[string]interface{}{
		"document":     result.Document,
		"completedIds": result.CompletedIDs,
		"notCompleted": result.NotCompleted,
	}
	// Partial completion is still a success, but unfinished ids are explicit.
	writeOK(w, payload, len(result.CompletedIDs), traceID)
}

// DeleteBlock removes a block and parks its subtree in the pending area.
func (h *Handler) DeleteBlock(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	var req idRequest
	if !decode(w, r, &req, traceID) {
		return
	}
	result := h.Store.Delete(req.ID)
	if len(result.CompletedIDs) == 0 {
		writeError(w, http.StatusNotFound, "delete_failed",
			"block was not deleted; see notCompleted", traceID)
		return
	}
	payload := map[string]interface{}{
		"document":     result.Document,
		"completedIds": result.CompletedIDs,
		"notCompleted": result.NotCompleted,
		"pending":      h.Store.Pending(),
	}
	writeOK(w, payload, len(result.CompletedIDs), traceID)
}

// GetPending returns blocks held in the pending area.
func (h *Handler) GetPending(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	pending := h.Store.Pending()
	writeOK(w, pending, len(pending), traceID)
}

// RestorePending returns a pending subtree to root level.
func (h *Handler) RestorePending(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	var req idRequest
	if !decode(w, r, &req, traceID) {
		return
	}
	if err := h.Store.Restore(req.ID); err != nil {
		writeError(w, http.StatusNotFound, "restore_failed", err.Error(), traceID)
		return
	}
	doc, pending := h.Store.Snapshot()
	doc.PendingIDs = pendingIDs(pending)
	writeOK(w, doc, len(doc.Blocks), traceID)
}

// PurgePending permanently discards a pending block.
func (h *Handler) PurgePending(w http.ResponseWriter, r *http.Request) {
	traceID := newTraceID()
	var req idRequest
	if !decode(w, r, &req, traceID) {
		return
	}
	if err := h.Store.Purge(req.ID); err != nil {
		writeError(w, http.StatusNotFound, "purge_failed", err.Error(), traceID)
		return
	}
	writeOK(w, h.Store.Pending(), len(h.Store.Pending()), traceID)
}

func pendingIDs(pending []blocks.Block) []string {
	ids := make([]string, 0, len(pending))
	for _, b := range pending {
		ids = append(ids, b.ID)
	}
	return ids
}

func rootIDs(matched []blocks.Block) []string {
	ids := make([]string, 0, len(matched))
	for _, b := range matched {
		ids = append(ids, b.ID)
	}
	return ids
}
