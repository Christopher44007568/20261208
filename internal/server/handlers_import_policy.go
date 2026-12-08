package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"cspreplay/internal/model"
	"cspreplay/internal/replay"
	"cspreplay/internal/store"
)

type importRequest struct {
	Content    string `json:"content"`
	SourceName string `json:"sourceName"`
	Sample     bool   `json:"sample"`
}

func (srv *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取导入内容失败: "+err.Error())
		return
	}

	// Preferred envelope: {"content": "...", "sourceName": "...", "sample": true}.
	var req importRequest
	isEnvelope := false
	if err := json.Unmarshal(rawBody, &req); err == nil && (req.Content != "" || req.Sample) {
		isEnvelope = true
	}

	var payload []byte
	source := "直接提交的违规事件"
	formatHint := ""
	if isEnvelope {
		source = strings.TrimSpace(req.SourceName)
		if req.Sample {
			payload = srv.SeedReports
			if source == "" {
				source = "sample-csp-reports.json"
			}
		} else {
			payload = []byte(req.Content)
			if source == "" {
				source = "粘贴导入的违规事件"
			}
		}
	} else {
		// Raw CSP payload: a report envelope, bare report, JSON array or JSONL.
		payload = rawBody
		if name := r.URL.Query().Get("sourceName"); name != "" {
			source = name
		}
		formatHint = r.URL.Query().Get("format")
	}
	if len(strings.TrimSpace(string(payload))) == 0 {
		writeError(w, http.StatusBadRequest, "没有可导入的事件内容")
		return
	}
	parsed, err := model.ParsePayload(payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if formatHint != "" {
		parsed.Format = formatHint
	}
	batch, added, skipped, err := srv.Store.ImportReports(parsed.Reports, source, parsed.Format)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch":        batch,
		"addedCount":   len(added),
		"skippedCount": skipped,
		"events":       added,
		"format":       parsed.Format,
		"state":        srv.stateDTO(),
	})
}

func (srv *Server) handleImportFile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "表单解析失败（请使用 file 字段上传）: "+err.Error())
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少上传文件字段 file")
		return
	}
	defer file.Close()
	payload, err := io.ReadAll(io.LimitReader(file, 16<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取上传文件失败: "+err.Error())
		return
	}
	parsed, err := model.ParsePayload(payload)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	batch, added, skipped, err := srv.Store.ImportReports(parsed.Reports, header.Filename, parsed.Format)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch":        batch,
		"addedCount":   len(added),
		"skippedCount": skipped,
		"events":       added,
		"format":       parsed.Format,
		"state":        srv.stateDTO(),
	})
}

type policyRequest struct {
	Text string `json:"text"`
	Note string `json:"note"`
}

func (srv *Server) handlePolicyVersions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"versions":        srv.Store.Policies(),
		"currentPolicyId": srv.Store.CurrentPolicy().ID,
	})
}

func (srv *Server) handlePolicyUpdate(w http.ResponseWriter, r *http.Request) {
	var req policyRequest
	if !decodeBody(w, r, &req) {
		return
	}
	result, err := srv.Store.AddPolicyVersion(req.Text, req.Note)
	if errors.Is(err, store.ErrPolicyUnchanged) {
		writeJSON(w, http.StatusOK, map[string]any{
			"unchanged": true,
			"message":   err.Error(),
			"current":   srv.Store.CurrentPolicy(),
		})
		return
	}
	if err != nil {
		// Invalid CSP text is a client error; the current policy stays intact.
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Preview the incremental scope: only events governed by changed rules.
	planReq := replay.Request{
		Trigger:           "policy-change",
		Scope:             store.Scope{Kind: "affected"},
		PolicyID:          result.Version.ID,
		PreviousPolicyID:  result.Previous.ID,
		ChangedDirectives: result.ChangeNames,
	}
	affected, planErr := srv.Engine.PreviewAffected(planReq)
	affectedIDs := make([]string, 0, len(affected))
	for _, ev := range affected {
		affectedIDs = append(affectedIDs, ev.ID)
	}
	if planErr != nil {
		writeError(w, http.StatusInternalServerError, "受影响事件计算失败: "+planErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"update":           result,
		"affectedCount":    len(affectedIDs),
		"affectedEventIds": affectedIDs,
		"replayRequest":    planReq,
		"state":            srv.stateDTO(),
	})
}
