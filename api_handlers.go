package dqrulebench

import (
	"net/http"
)

type enabledRequest struct {
	Enabled bool `json:"enabled"`
}

type expectedRequest struct {
	RuleID        string `json:"ruleId"`
	ExpectedHit   *bool  `json:"expectedHit,omitempty"`
	ExpectedError bool   `json:"expectedError,omitempty"`
}

type importSamplesRequest struct {
	Samples []Sample `json:"samples"`
}

type checkpointRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"rules": s.bench.Store().ListRules()})
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var rule Rule
	if !decodeBody(w, r, &rule) {
		return
	}
	if rule.Operator == "" {
		writeAPIError(w, newAPIError(CodeBadRequest, 400, "rule.operator 不能为空"))
		return
	}
	created, err := s.bench.Store().CreateRule(rule)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "status": "created", "rule": created})
}

func (s *Server) handleEditRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var rule Rule
	if !decodeBody(w, r, &rule) {
		return
	}
	updated, err := s.bench.Store().EditRule(id, rule)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "updated", "rule": updated})
}

func (s *Server) handleSetRuleEnabled(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req enabledRequest
	if !decodeBody(w, r, &req) {
		return
	}
	rep, err := s.bench.SetRuleEnabledAndRecompute(id, req.Enabled)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	rule, _ := s.bench.Store().GetRule(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "status": "recomputed", "rule": rule, "recompute": rep,
	})
}

func (s *Server) handleListSamples(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"samples": s.bench.Store().ListSamples()})
}

func (s *Server) handleAddSample(w http.ResponseWriter, r *http.Request) {
	var sample Sample
	if !decodeBody(w, r, &sample) {
		return
	}
	created, err := s.bench.Store().AddSample(sample)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "status": "created", "sample": created})
}

func (s *Server) handleImportSamples(w http.ResponseWriter, r *http.Request) {
	var req importSamplesRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if len(req.Samples) == 0 {
		writeAPIError(w, newAPIError(CodeBadRequest, 400, "samples 不能为空"))
		return
	}
	res, err := s.bench.Store().ImportSamples(req.Samples)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "imported", "import": res})
}

func (s *Server) handleSetExpected(w http.ResponseWriter, r *http.Request) {
	sampleID := r.PathValue("id")
	var req expectedRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.RuleID == "" {
		writeAPIError(w, newAPIError(CodeBadRequest, 400, "ruleId 不能为空"))
		return
	}
	if req.ExpectedHit != nil {
		if err := s.bench.Store().SetExpected(sampleID, req.RuleID, *req.ExpectedHit); err != nil {
			writeAPIError(w, err)
			return
		}
	}
	if req.ExpectedError {
		if err := s.bench.Store().SetExpectedError(sampleID, req.RuleID, true); err != nil {
			writeAPIError(w, err)
			return
		}
	}
	sample, _ := s.bench.Store().GetSample(sampleID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "expected_updated", "sample": sample})
}

func (s *Server) handleDeleteObject(w http.ResponseWriter, r *http.Request) {
	objectID := r.PathValue("id")
	if !s.bench.Store().DeleteObject(objectID) {
		writeAPIError(w, newAPIError(CodeNotFound, 404, "原始对象不存在: "+objectID))
		return
	}
	invalidated := s.bench.InvalidateObjects(objectID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "status": "object_deleted", "objectId": objectID,
		"invalidatedReviews": invalidated,
	})
}

func (s *Server) handleRehearse(w http.ResponseWriter, r *http.Request) {
	var req RehearseRequest
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	result, err := s.bench.Rehearse(req)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "rehearsed", "rehearsal": result})
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"runs": s.bench.ListRuns(), "gen": s.bench.CurrentGen()})
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, ok := s.bench.GetRun(r.PathValue("id"))
	if !ok {
		writeAPIError(w, ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "run": run})
}

func (s *Server) handleCreateCheckpoint(w http.ResponseWriter, r *http.Request) {
	var req checkpointRequest
	if r.ContentLength != 0 {
		if !decodeBody(w, r, &req) {
			return
		}
	}
	cp := s.bench.CreateCheckpoint(req.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "status": "checkpoint_created", "checkpoint": cp})
}

func (s *Server) handleListCheckpoints(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"checkpoints": s.bench.ListCheckpoints()})
}

func (s *Server) handleRestoreCheckpoint(w http.ResponseWriter, r *http.Request) {
	res, err := s.bench.RestoreCheckpoint(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "checkpoint_restored", "restore": res})
}

func (s *Server) handleListReviews(w http.ResponseWriter, r *http.Request) {
	statusFilter := r.URL.Query().Get("status")
	writeJSON(w, http.StatusOK, map[string]any{"reviews": s.bench.ListReviews(statusFilter)})
}

func (s *Server) handleConfirmReview(w http.ResponseWriter, r *http.Request) {
	item, err := s.bench.ConfirmReview(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": ReviewConfirmed, "review": item})
}

func (s *Server) handleRejectReview(w http.ResponseWriter, r *http.Request) {
	item, err := s.bench.RejectReview(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": ReviewRejected, "review": item})
}

func (s *Server) handleListEvidence(w http.ResponseWriter, r *http.Request) {
	ruleID := r.URL.Query().Get("ruleId")
	writeJSON(w, http.StatusOK, map[string]any{"evidence": s.bench.EvidenceLog(ruleID)})
}

func (s *Server) handleListCells(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"cells": s.bench.CachedCells()})
}
