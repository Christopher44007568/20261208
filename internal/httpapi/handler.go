package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"auditcanvas/internal/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Mux 注册全部 API 路由。
func (h *Handler) Mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/canvas", h.getCanvas)
	mux.HandleFunc("POST /api/evidence", h.createEvidence)
	mux.HandleFunc("POST /api/evidence/{id}/versions", h.addVersion)
	mux.HandleFunc("DELETE /api/evidence/{id}", h.deleteEvidence)
	mux.HandleFunc("POST /api/evidence/{id}/restore", h.restoreEvidence)
	mux.HandleFunc("POST /api/relations", h.createRelation)
	mux.HandleFunc("PUT /api/relations/{id}", h.updateRelation)
	mux.HandleFunc("DELETE /api/relations/{id}", h.removeRelation)
	mux.HandleFunc("POST /api/reviews/{id}/resolve", h.resolveReview)
	mux.HandleFunc("POST /api/findings/{id}/approve", h.approveFinding)
	mux.HandleFunc("POST /api/findings/{id}/reject", h.rejectFinding)
	mux.HandleFunc("GET /api/evidence/{id}/diff", h.diffVersions)
	mux.HandleFunc("POST /api/test/results", h.ingestTestResult)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var conflict *service.ConflictError
	switch {
	case errors.As(err, &conflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, service.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, service.ErrConflictBasis), errors.Is(err, service.ErrInvalidType),
		errors.Is(err, service.ErrInvalidVersion):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, service.ErrDeleted):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, service.ErrStaleConclusion), errors.Is(err, service.ErrCannotApprove):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (h *Handler) getCanvas(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.Canvas())
}

func (h *Handler) createEvidence(w http.ResponseWriter, r *http.Request) {
	var in service.CreateEvidenceInput
	if err := decode(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ev, err := h.svc.CreateEvidence(in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (h *Handler) addVersion(w http.ResponseWriter, r *http.Request) {
	var in service.AddVersionInput
	if err := decode(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ev, err := h.svc.AddEvidenceVersion(r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (h *Handler) deleteEvidence(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteEvidence(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) restoreEvidence(w http.ResponseWriter, r *http.Request) {
	ev, err := h.svc.RestoreEvidence(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ev)
}

func (h *Handler) createRelation(w http.ResponseWriter, r *http.Request) {
	var in service.RelationInput
	if err := decode(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rel, err := h.svc.CreateRelation(in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rel)
}

func (h *Handler) updateRelation(w http.ResponseWriter, r *http.Request) {
	var in service.RelationInput
	if err := decode(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rel, err := h.svc.UpdateRelation(r.PathValue("id"), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rel)
}

func (h *Handler) removeRelation(w http.ResponseWriter, r *http.Request) {
	entry := r.URL.Query().Get("entry")
	basis := r.URL.Query().Get("conflictBasis")
	if err := h.svc.RemoveRelation(r.PathValue("id"), entry, basis); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) resolveReview(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ResolveReview(r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) approveFinding(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.ApproveFinding(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (h *Handler) rejectFinding(w http.ResponseWriter, r *http.Request) {
	f, err := h.svc.RejectFinding(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (h *Handler) diffVersions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" || to == "" || !isInt(from) || !isInt(to) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "from/to 必须为版本号整数"})
		return
	}
	diff, err := h.svc.DiffVersions(r.PathValue("id"), atoi(from), atoi(to))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (h *Handler) ingestTestResult(w http.ResponseWriter, r *http.Request) {
	var tr service.TestResult
	if err := decode(r, &tr); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ev, rels, err := h.svc.IngestTestResult(tr)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"evidence": ev, "relations": rels})
}

func isInt(s string) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
