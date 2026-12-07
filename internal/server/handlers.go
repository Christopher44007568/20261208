package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"popovercompat/internal/runner"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "invalid_request", "service": runner.Service,
			"message": "请求体必须是有效 JSON",
		})
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "invalid_request", "service": runner.Service,
			"message": "请求体只能包含一个 JSON 对象",
		})
		return false
	}
	return true
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": runner.Service, "version": runner.Version,
		"contractVersion": runner.ContractVersion,
		"status":          "ok", "ok": true, "event": "health",
		"testEndpoint": "/api/test-runs",
		"retryPolicy":  "同一 requestId 的首次请求返回 503/retryable，重试继续原测试",
		"strategies": []map[string]string{
			{"id": "native", "capability": "native-popover"},
			{"id": "anchor", "capability": "css-anchor-positioning"},
			{"id": "measure", "capability": "measurement-fallback"},
		},
		"agreedFields": []string{
			"service", "version", "event", "requestId", "attempt", "strategy",
			"effectiveStrategy", "status", "ok", "retryable", "capability",
			"capabilitySupported", "fallbackUsed", "focusReturned",
			"statePreserved", "repositioned", "checks",
		},
	})
}

func (s *Server) handleTestRun(w http.ResponseWriter, r *http.Request) {
	var req runner.TestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	result, err := s.runner.Execute(req)
	if err != nil {
		var invalid runner.InvalidRequestError
		status := http.StatusUnprocessableEntity
		if errors.As(err, &invalid) {
			writeJSON(w, status, map[string]any{
				"status": "invalid_request", "ok": false, "error": invalid.Error(),
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"status": "failed", "ok": false, "error": err.Error(),
		})
		return
	}

	httpStatus := http.StatusOK
	if result.Retryable {
		httpStatus = http.StatusServiceUnavailable
	}
	s.logger.Info("popover_test_result",
		"service", result.Service,
		"version", result.Version,
		"contract_version", result.ContractVersion,
		"event", result.Event,
		"request_id", result.RequestID,
		"attempt", result.Attempt,
		"strategy", result.Strategy,
		"effective_strategy", result.EffectiveStrategy,
		"status", result.Status,
		"retryable", result.Retryable,
		"capability", result.Capability,
		"capability_supported", result.CapabilitySupported,
		"fallback_used", result.FallbackUsed,
		"focus_returned", result.FocusReturned,
		"state_preserved", result.StatePreserved,
		"repositioned", result.Repositioned,
		"http_status", httpStatus,
	)
	writeJSON(w, httpStatus, result)
}

func (s *Server) handleTestHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": runner.Service, "status": "ok",
		"items": s.runner.History(20),
	})
}

func (s *Server) handleCreateCheckpoint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string          `json:"name"`
		Snapshot json.RawMessage `json:"snapshot"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Snapshot) == 0 || !json.Valid(req.Snapshot) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"status": "invalid_request", "message": "snapshot 必须是有效 JSON",
		})
		return
	}
	if req.Name == "" {
		req.Name = "未命名检查点"
	}
	cp := Checkpoint{
		ID: runner.NewRequestID(), Name: req.Name,
		Snapshot: req.Snapshot, CreatedAt: time.Now().UTC(),
	}
	s.checkpoints.mu.Lock()
	s.checkpoints.items = append(s.checkpoints.items, cp)
	if len(s.checkpoints.items) > 30 {
		s.checkpoints.items = s.checkpoints.items[len(s.checkpoints.items)-30:]
	}
	s.checkpoints.mu.Unlock()
	s.logger.Info("checkpoint_saved", "event", "checkpoint_saved", "checkpoint_id", cp.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"status": "created", "ok": true, "checkpoint": cp,
	})
}

func (s *Server) handleListCheckpoints(w http.ResponseWriter, r *http.Request) {
	s.checkpoints.mu.Lock()
	items := make([]Checkpoint, len(s.checkpoints.items))
	copy(items, s.checkpoints.items)
	s.checkpoints.mu.Unlock()
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "items": items})
}

func (s *Server) handleRestoreCheckpoint(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	s.checkpoints.mu.Lock()
	var found *Checkpoint
	for i := range s.checkpoints.items {
		if s.checkpoints.items[i].ID == id {
			cp := s.checkpoints.items[i]
			found = &cp
			break
		}
	}
	s.checkpoints.mu.Unlock()
	if found == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"status": "not_found", "message": fmt.Sprintf("检查点 %s 不存在", id),
		})
		return
	}
	s.logger.Info("checkpoint_restored", "event", "checkpoint_restored", "checkpoint_id", found.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "restored", "ok": true, "checkpoint": found,
	})
}
