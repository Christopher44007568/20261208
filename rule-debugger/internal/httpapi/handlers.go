package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"ruledebugger/internal/session"
)

// requestID preserves the original request identity: an explicit
// X-Request-ID header wins, otherwise one is generated and echoed back.
func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-ID"); id != "" {
		return id
	}
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "req-fallback"
	}
	return "req-" + hex.EncodeToString(buf)
}

func (s *Server) handleSample(w http.ResponseWriter, r *http.Request) {
	writeOK(w, r, graphPayload(s.manager.Graph()))
}

type startRequest struct {
	Variables   map[string]any  `json:"variables"`
	Breakpoints map[string]bool `json:"breakpoints"`
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var req startRequest
	if err := decode(r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, r, http.StatusBadRequest, "BAD_REQUEST", "请求体解析失败: "+err.Error())
		return
	}
	sess, trace, err := s.manager.Start(req.Variables, req.Breakpoints)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "EVALUATION_FAILED", err.Error())
		return
	}
	writeOK(w, r, map[string]any{
		"session": sess,
		"trace":   trace,
	})
}

type taskRequest struct {
	TaskID int64 `json:"taskId"`
}

func (s *Server) handleStep(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	sess, err := s.manager.Step(req.TaskID)
	if err != nil {
		writeSessionError(w, r, err)
		return
	}
	writeOK(w, r, map[string]any{"session": sess, "trace": sess.Trace})
}

func (s *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	sess, err := s.manager.Resume(req.TaskID)
	if err != nil {
		writeSessionError(w, r, err)
		return
	}
	writeOK(w, r, map[string]any{"session": sess, "trace": sess.Trace})
}

type replayRequest struct {
	TaskID    int64          `json:"taskId"`
	Variables map[string]any `json:"variables"`
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	var req replayRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	sess, trace, err := s.manager.Replay(req.TaskID, req.Variables)
	if err != nil {
		writeSessionError(w, r, err)
		return
	}
	writeOK(w, r, map[string]any{
		"session":           sess,
		"trace":             trace,
		"highlightsCleared": true,
	})
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if err := s.manager.Cancel(req.TaskID); err != nil {
		writeSessionError(w, r, err)
		return
	}
	writeOK(w, r, map[string]any{
		"taskId": req.TaskID,
		"status": session.StatusCanceled,
	})
}

type breakpointRequest struct {
	TaskID  int64  `json:"taskId"`
	NodeID  string `json:"nodeId"`
	Enabled bool   `json:"enabled"`
}

func (s *Server) handleBreakpoint(w http.ResponseWriter, r *http.Request) {
	var req breakpointRequest
	if err := decode(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	sess, err := s.manager.SetBreakpoint(req.TaskID, req.NodeID, req.Enabled)
	if err != nil {
		writeSessionError(w, r, err)
		return
	}
	writeOK(w, r, map[string]any{"session": sess})
}

func (s *Server) handleBump(w http.ResponseWriter, r *http.Request) {
	graph := s.manager.BumpGraphVersion()
	writeOK(w, r, map[string]any{
		"graph":             graph,
		"oldTasksInvalid":   true,
		"invalidTaskReason": "版本变化后旧任务编号失效",
	})
}

func writeSessionError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, session.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "TASK_NOT_FOUND", err.Error())
	case errors.Is(err, session.ErrStaleVersion):
		writeError(w, r, http.StatusConflict, "STALE_VERSION", err.Error())
	case errors.Is(err, session.ErrTaskCanceled):
		writeError(w, r, http.StatusConflict, "TASK_CANCELED", err.Error())
	case errors.Is(err, session.ErrTaskFinished):
		writeError(w, r, http.StatusConflict, "TASK_FINISHED", err.Error())
	default:
		writeError(w, r, http.StatusUnprocessableEntity, "SESSION_ERROR", err.Error())
	}
}
