package server

import (
	"net/http"
	"strings"
	"time"
)

type applyItem struct {
	AnomalyID string `json:"anomalyId"`
	RuleID    string `json:"ruleId"`
}

type applyRequest struct {
	Items []applyItem `json:"items"`
}

type itemResult struct {
	AnomalyID  string      `json:"anomalyId"`
	RecordID   string      `json:"recordId"`
	Field      string      `json:"field"`
	OK         bool        `json:"ok"`
	ErrorCode  string      `json:"errorCode,omitempty"`
	Error      string      `json:"error,omitempty"`
	Suggestion *Suggestion `json:"suggestion,omitempty"`
}

func containsID(ids []string, target string) bool {
	for _, id := range ids {
		if id == target {
			return true
		}
	}
	return false
}

// applyBatch 只处理请求中显式选中的异常项，逐项独立成功/失败，互不影响。
func (a *App) applyBatch(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var req applyRequest
	if err := decodeBody(r, &req); err != nil || len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "items 不能为空，批量操作只处理选中项")
		return
	}

	results := make([]itemResult, 0, len(req.Items))
	err := a.store.With(key, true, func(sc *Scenario, fc *FaultConfig) error {
		for _, item := range req.Items {
			result := itemResult{AnomalyID: item.AnomalyID}
			handled := false
			for _, rec := range sc.Records {
				an := findAnomaly(rec, item.AnomalyID)
				if an == nil {
					continue
				}
				handled = true
				result.RecordID = rec.ID
				result.Field = an.Field

				if containsID(fc.FailApplyAnomalyIDs, item.AnomalyID) {
					an.Status = "failed"
					an.FailureReason = "模拟失败：规则引擎处理该字段时抛出异常"
					an.UpdatedAt = time.Now()
					result.OK = false
					result.ErrorCode = "APPLY_FAILED"
					result.Error = an.FailureReason
					sc.Evidence = append(sc.Evidence, Evidence{
						ID: "ev-" + an.ID + "-fail", RecordID: rec.ID, Field: an.Field,
						Action: "failed", Reason: an.FailureReason, At: time.Now(),
					})
					break
				}

				rule, reason, ok := chooseRule(*an, item.RuleID)
				if !ok {
					an.Status = "failed"
					an.FailureReason = "没有匹配的修复规则"
					result.OK = false
					result.ErrorCode = "NO_RULE"
					result.Error = an.FailureReason
					break
				}

				fieldState := rec.Fields[an.Field]
				oldValue := fieldState.Value
				newValue := rule.Apply(oldValue)
				fieldState.History = append(fieldState.History, oldValue)
				fieldState.Value = newValue
				fieldState.Version++
				fieldState.UpdatedBy = "suggestion:" + an.ID
				rec.Fields[an.Field] = fieldState

				suggestion := &Suggestion{
					ID: "sug-" + an.ID, RecordID: rec.ID, Field: an.Field,
					FieldVersion: fieldState.Version, RuleID: rule.ID,
					OriginalValue: oldValue, SuggestedValue: newValue,
					Reason: reason, Applied: true, AppliedAt: time.Now(),
					CreatedAt: time.Now(),
				}
				an.Suggestion = suggestion
				an.BindingVersion = fieldState.Version
				an.Status = "repaired"
				an.FailureReason = ""
				an.UpdatedAt = time.Now()
				result.OK = true
				result.Suggestion = suggestion
				sc.Evidence = append(sc.Evidence, Evidence{
					ID: "ev-" + an.ID + "-apply", RecordID: rec.ID, Field: an.Field,
					RuleID: rule.ID, Action: "applied",
					FromValue: oldValue, ToValue: newValue, Reason: reason, At: time.Now(),
				})
				break
			}
			if !handled {
				result.OK = false
				result.ErrorCode = "ANOMALY_NOT_FOUND"
				result.Error = "异常不存在: " + item.AnomalyID
			}
			results = append(results, result)
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "SCENARIO_NOT_FOUND", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func chooseRule(an Anomaly, explicitRuleID string) (Rule, string, bool) {
	if explicitRuleID != "" {
		if rule, ok := Rules[explicitRuleID]; ok {
			return rule, "按用户选择的规则「" + rule.Name + "」修复", true
		}
	}
	return ruleForAnomaly(an)
}

type anomalyRequest struct {
	AnomalyID string `json:"anomalyId"`
}

// rollback 恢复上一版本值：历史栈最后一项就是应用建议/修改前的原值。
func (a *App) rollback(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var req anomalyRequest
	if err := decodeBody(r, &req); err != nil || req.AnomalyID == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "anomalyId 不能为空")
		return
	}
	err := a.store.With(key, true, func(sc *Scenario, _ *FaultConfig) error {
		for _, rec := range sc.Records {
			an := findAnomaly(rec, req.AnomalyID)
			if an == nil {
				continue
			}
			fieldState := rec.Fields[an.Field]
			if len(fieldState.History) < 2 {
				return &APIError{Code: "NO_HISTORY", Message: "该字段没有可回退的历史值"}
			}
			oldValue := fieldState.Value
			prev := fieldState.History[len(fieldState.History)-1]
			fieldState.History = fieldState.History[:len(fieldState.History)-1]
			fieldState.Value = prev
			fieldState.Version++
			fieldState.UpdatedBy = "rollback"
			rec.Fields[an.Field] = fieldState

			if an.Status == "repaired" {
				an.Status = "open"
			}
			if an.Suggestion != nil {
				an.Suggestion.Applied = false
			}
			an.UpdatedAt = time.Now()
			sc.Evidence = append(sc.Evidence, Evidence{
				ID: "ev-" + an.ID + "-rollback", RecordID: rec.ID, Field: an.Field,
				Action: "rollback", FromValue: oldValue, ToValue: prev,
				Reason: "用户回退到上一建议，恢复原值", At: time.Now(),
			})
			return nil
		}
		return &APIError{Code: "ANOMALY_NOT_FOUND", Message: "异常不存在: " + req.AnomalyID}
	})
	if err != nil {
		if apiErr, ok := err.(*APIError); ok {
			status := http.StatusConflict
			if apiErr.Code == "ANOMALY_NOT_FOUND" {
				status = http.StatusNotFound
			}
			writeError(w, status, apiErr.Code, apiErr.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type editRequest struct {
	Value string `json:"value"`
}

// editField 处理行内人工修改，版本递增后旧建议自动变为过期（Stale）。
func (a *App) editField(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	recordID := r.PathValue("id")
	fieldName := r.PathValue("field")
	var req editRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体格式错误")
		return
	}
	err := a.store.With(key, true, func(sc *Scenario, _ *FaultConfig) error {
		rec := findRecord(sc, recordID)
		if rec == nil {
			return &APIError{Code: "RECORD_NOT_FOUND", Message: "记录不存在: " + recordID}
		}
		fieldState, ok := rec.Fields[fieldName]
		if !ok {
			return &APIError{Code: "FIELD_NOT_FOUND", Message: "字段不存在: " + fieldName}
		}
		oldValue := fieldState.Value
		fieldState.History = append(fieldState.History, oldValue)
		fieldState.Value = req.Value
		fieldState.Version++
		fieldState.UpdatedBy = "manual"
		rec.Fields[fieldName] = fieldState
		sc.Evidence = append(sc.Evidence, Evidence{
			ID:       "ev-" + recordID + "-" + fieldName + "-manual",
			RecordID: recordID, Field: fieldName, Action: "manual",
			FromValue: oldValue, ToValue: req.Value,
			Reason: "用户在行内工作台人工修改", At: time.Now(),
		})
		return nil
	})
	if err != nil {
		if apiErr, ok := err.(*APIError); ok {
			writeError(w, http.StatusNotFound, apiErr.Code, apiErr.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type commitRequest struct {
	RecordIDs []string `json:"recordIds"`
}

type commitResult struct {
	RecordID string `json:"recordId"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
}

// commit 部分失败不回滚：成功项保留成功状态，失败项保留失败原因。
func (a *App) commit(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var req commitRequest
	if err := decodeBody(r, &req); err != nil || len(req.RecordIDs) == 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "recordIds 不能为空")
		return
	}
	results := make([]commitResult, 0, len(req.RecordIDs))
	err := a.store.With(key, true, func(sc *Scenario, fc *FaultConfig) error {
		for _, recordID := range req.RecordIDs {
			rec := findRecord(sc, recordID)
			if rec == nil {
				results = append(results, commitResult{
					RecordID: recordID, OK: false, Error: "记录不存在",
				})
				continue
			}
			if containsID(fc.FailCommitRecordIDs, recordID) {
				results = append(results, commitResult{
					RecordID: recordID, OK: false,
					Error: "模拟失败：下游系统拒绝该记录（校验未通过）",
				})
				continue
			}
			rec.SubmitOK = true
			results = append(results, commitResult{RecordID: recordID, OK: true})
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "SCENARIO_NOT_FOUND", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// cancel 用于某步骤失败后取消处理：不删除任何状态与依据，只把异常标记为已取消。
func (a *App) cancel(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var req anomalyRequest
	if err := decodeBody(r, &req); err != nil || req.AnomalyID == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "anomalyId 不能为空")
		return
	}
	err := a.store.With(key, true, func(sc *Scenario, _ *FaultConfig) error {
		for _, rec := range sc.Records {
			an := findAnomaly(rec, req.AnomalyID)
			if an == nil {
				continue
			}
			reason := an.FailureReason
			an.Status = "cancelled"
			an.UpdatedAt = time.Now()
			sc.Evidence = append(sc.Evidence, Evidence{
				ID: "ev-" + an.ID + "-cancel", RecordID: rec.ID, Field: an.Field,
				Action: "cancelled", Reason: "用户取消处理，保留对象状态与依据：" +
					strings.TrimSpace(reason), At: time.Now(),
			})
			return nil
		}
		return &APIError{Code: "ANOMALY_NOT_FOUND", Message: "异常不存在: " + req.AnomalyID}
	})
	if err != nil {
		if apiErr, ok := err.(*APIError); ok {
			writeError(w, http.StatusNotFound, apiErr.Code, apiErr.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) getFaults(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	_ = a.store.With(key, false, func(_ *Scenario, fc *FaultConfig) error {
		if fc.TimeoutPending == nil {
			fc.TimeoutPending = []string{}
		}
		if fc.FailApplyAnomalyIDs == nil {
			fc.FailApplyAnomalyIDs = []string{}
		}
		if fc.FailCommitRecordIDs == nil {
			fc.FailCommitRecordIDs = []string{}
		}
		writeJSON(w, http.StatusOK, fc)
		return nil
	})
}

func (a *App) updateFaults(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var incoming FaultConfig
	if err := decodeBody(r, &incoming); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "请求体格式错误")
		return
	}
	err := a.store.With(key, true, func(_ *Scenario, fc *FaultConfig) error {
		timedOut := fc.timedOut
		*fc = incoming
		fc.timedOut = timedOut
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "SCENARIO_NOT_FOUND", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) reset(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if err := a.store.Reset(key); err != nil {
		writeError(w, http.StatusNotFound, "SCENARIO_NOT_FOUND", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
