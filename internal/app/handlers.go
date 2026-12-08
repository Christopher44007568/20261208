package app

import (
	"io"
	"net/http"
	"strconv"

	"download-intent-confirmer/internal/intent"
)

var categoryLabels = map[string]string{
	"all":      "全部",
	"archive":  "压缩包",
	"document": "文档",
	"image":    "图片",
	"data":     "数据",
}

type linkView struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Category      string          `json:"category"`
	CategoryLabel string          `json:"categoryLabel"`
	Snapshot      intent.Snapshot `json:"snapshot"`
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	sid := resolveSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"sessionId": sid})
}

func (s *Server) handleLinks(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")
	if filter == "" {
		filter = "all"
	}
	links := s.Service.Store.Links()
	views := make([]linkView, 0, len(links))
	for _, link := range links {
		if filter != "all" && link.Category != filter {
			continue
		}
		views = append(views, linkView{
			ID: link.ID, Title: link.Title, Category: link.Category,
			CategoryLabel: categoryLabels[link.Category], Snapshot: link.Base,
		})
	}
	filters := []map[string]string{
		{"id": "all", "label": categoryLabels["all"]},
		{"id": "archive", "label": categoryLabels["archive"]},
		{"id": "document", "label": categoryLabels["document"]},
		{"id": "image", "label": categoryLabels["image"]},
		{"id": "data", "label": categoryLabels["data"]},
	}
	writeJSON(w, http.StatusOK, map[string]any{"filters": filters, "links": views})
}

func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	var req struct {
		LinkID string `json:"linkId"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	result, appErr := s.Service.Prepare(r.Context(), sessionID, req.LinkID, r.Referer())
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListIntents(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"intents": s.Service.Reg.ListSession(sessionID)})
}

func (s *Server) handleGetIntent(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	current, appErr := s.Service.GetIntent(sessionID, r.PathValue("id"))
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"intent": current})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	var req struct {
		Source string `json:"source"`
	}
	_ = decodeBody(w, r, &req)
	result, appErr := s.Service.Refresh(r.Context(), sessionID, r.PathValue("id"), req.Source)
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleConcurrentBump(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	result, appErr := s.Service.ConcurrentBump(r.Context(), sessionID, r.PathValue("id"))
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	var req ConfirmRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.BrowserReferer == "" {
		req.BrowserReferer = r.Referer()
	}
	result, appErr := s.Service.Confirm(r.Context(), sessionID, r.PathValue("id"), req)
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeBody(w, r, &req)
	result, appErr := s.Service.Cancel(r.Context(), sessionID, r.PathValue("id"), req.Reason)
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"tasks": s.Service.Tasks.ListSession(sessionID)})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	task, ok := s.Service.Tasks.Get(r.PathValue("id"))
	if !ok || task.SessionID != sessionID {
		writeAppError(w, intent.NewError(intent.CodeTaskNotFound, "下载任务不存在",
			"任务 ID 无效或不属于当前会话", http.StatusNotFound))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleListGrants(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"grants": s.Service.Grants.ListSession(sessionID)})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"events": s.Service.AuditList(sessionID)})
}

func (s *Server) handleTaskDownload(w http.ResponseWriter, r *http.Request) {
	sessionID := resolveSession(w, r)
	task, upstream, appErr := s.Service.OpenDownload(sessionID, r.PathValue("id"))
	if appErr != nil {
		writeAppError(w, appErr)
		return
	}
	defer upstream.Body.Close()

	headers := w.Header()
	headers.Set("Content-Type", task.Attrs.MIME)
	if disposition := upstream.Header.Get("Content-Disposition"); disposition != "" {
		headers.Set("Content-Disposition", disposition)
	}
	headers.Set("Content-Length", strconv.FormatInt(task.Attrs.SizeBytes, 10))
	headers.Set("X-Task-Id", task.ID)
	w.WriteHeader(http.StatusOK)

	written, copyErr := io.Copy(w, upstream.Body)
	if copyErr != nil || written != task.Attrs.SizeBytes {
		s.Service.FailDownload(task.ID, "流式传输中断："+copyErr.Error())
		return
	}
	s.Service.CompleteDownload(task.ID)
}
