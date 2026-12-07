package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"preview-isolator/internal/engine"
	"preview-isolator/internal/store"
)

type renderPayload struct {
	Data       map[string]any `json:"data"`
	LoopBudget int            `json:"loopBudget"`
	FailOnce   bool           `json:"failOnce"`
}

type renderResponse struct {
	Status      string                  `json:"status"`
	RequestID   string                  `json:"requestId"`
	Attempt     int                     `json:"attempt"`
	Retried     bool                    `json:"retried"`
	Output      string                  `json:"output"`
	Export      string                  `json:"export"`
	TemplateID  string                  `json:"templateId"`
	Iterations  int                     `json:"iterations,omitempty"`
	Budget      int                     `json:"budget,omitempty"`
	Diagnostics *engine.Error           `json:"diagnostics,omitempty"`
	LoopStopped *engine.LoopBudgetError `json:"loopStopped,omitempty"`
}

func (s *Server) handleRender(w http.ResponseWriter, r *http.Request) {
	templateID := r.PathValue("id")
	tpl, ok := s.store.GetTemplate(templateID)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "template not found")
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "cannot read request body")
		return
	}
	requestID := requestIdentity(r, body)
	payload, attempt, shouldFail := s.store.BeginRequest(
		requestID, "render", templateID, body, parseFailOnce(body))

	if shouldFail {
		rec := s.store.AppendRecord(requestID, "render", templateID,
			"failed", "simulated transient failure", 0, 0, "", string(payload))
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error":     "transient_failure",
			"message":   "simulated failure, retry with the same requestId",
			"requestId": requestID,
			"attempt":   attempt,
			"recordId":  rec.ID,
			"retryable": true,
		})
		return
	}

	var p renderPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		rec := s.store.AppendRecord(requestID, "render", templateID,
			"failed", "invalid JSON payload", 0, 0, "", string(payload))
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "invalid_json", "message": err.Error(), "recordId": rec.ID,
		})
		return
	}

	raw, renderErr := engine.Render(tpl.Source, p.Data, engine.RenderOptions{LoopBudget: p.LoopBudget})
	safe := engine.Sanitize(raw)

	resp := renderResponse{
		RequestID:  requestID,
		Attempt:    attempt,
		Retried:    attempt > 1,
		Output:     safe,
		Export:     buildExportDocument(safe),
		TemplateID: templateID,
	}

	switch {
	case renderErr == nil:
		resp.Status = "ok"
		s.store.AppendRecord(requestID, "render", templateID, "success", "", 0, 0, "", string(payload))
	default:
		var lb *engine.LoopBudgetError
		if errors.As(renderErr, &lb) {
			resp.Status = "loop_stopped"
			resp.LoopStopped = lb
			resp.Iterations = lb.Iterations
			resp.Budget = lb.Budget
			s.store.AppendRecord(requestID, "render", templateID, "loop_stopped",
				lb.Error(), 0, 0, "", string(payload))
			break
		}
		resp.Status = "error"
		var de *engine.Error
		if errors.As(renderErr, &de) {
			resp.Diagnostics = de
			s.store.AppendRecord(requestID, "render", templateID, "template_error",
				de.Error(), de.Line, de.Col, de.Expr, string(payload))
		} else {
			s.store.AppendRecord(requestID, "render", templateID, "failed",
				renderErr.Error(), 0, 0, "", string(payload))
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func parseFailOnce(body []byte) bool {
	var probe struct {
		FailOnce bool `json:"failOnce"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return false
	}
	return probe.FailOnce
}

func requestIdentity(r *http.Request, body []byte) string {
	if id := r.Header.Get("X-Request-Id"); id != "" {
		return id
	}
	if id := r.URL.Query().Get("requestId"); id != "" {
		return id
	}
	return store.DeriveRequestID(body)
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
