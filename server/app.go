package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type App struct {
	store *Store
}

func NewApp(store *Store) *App {
	return &App{store: store}
}

// RegisterRoutes 把 API 注册到根 mux，避免子 mux 挂在 /api/ 通配前缀时
// 方法路由被通配匹配覆盖。
func (a *App) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/scenarios", a.listScenarios)
	mux.HandleFunc("GET /api/scenarios/{key}/records", a.getRecords)
	mux.HandleFunc("POST /api/scenarios/{key}/suggest", a.suggest)
	mux.HandleFunc("POST /api/scenarios/{key}/apply", a.applyBatch)
	mux.HandleFunc("POST /api/scenarios/{key}/rollback", a.rollback)
	mux.HandleFunc("PUT /api/scenarios/{key}/records/{id}/fields/{field}", a.editField)
	mux.HandleFunc("POST /api/scenarios/{key}/commit", a.commit)
	mux.HandleFunc("POST /api/scenarios/{key}/cancel", a.cancel)
	mux.HandleFunc("GET /api/scenarios/{key}/faults", a.getFaults)
	mux.HandleFunc("PUT /api/scenarios/{key}/faults", a.updateFaults)
	mux.HandleFunc("POST /api/scenarios/{key}/reset", a.reset)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, APIError{Message: message, Code: code})
}

func decodeBody(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		println(r.Method, r.URL.Path, time.Since(start).String())
	})
}

func (a *App) listScenarios(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"scenarios": a.store.ScenarioMeta()})
}

// annotateScenario 在返回前计算建议的过期标记：建议绑定的字段版本与当前不一致即过期。
func annotateScenario(sc *Scenario) *Scenario {
	if sc.Evidence == nil {
		sc.Evidence = []Evidence{}
	}
	for _, rec := range sc.Records {
		if rec.Anomalies == nil {
			rec.Anomalies = []Anomaly{}
		}
		for idx := range rec.Anomalies {
			an := &rec.Anomalies[idx]
			if an.Suggestion != nil {
				an.Suggestion.Stale = an.Suggestion.FieldVersion != rec.Fields[an.Field].Version
			}
		}
	}
	return sc
}

func (a *App) getRecords(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	err := a.store.With(key, false, func(sc *Scenario, _ *FaultConfig) error {
		writeJSON(w, http.StatusOK, annotateScenario(sc))
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "SCENARIO_NOT_FOUND", err.Error())
	}
}

type suggestRequest struct {
	AnomalyID string `json:"anomalyId"`
}

// suggest 模拟本地联调：先返回超时，前端重试后才真正给出修复建议。
func (a *App) suggest(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var req suggestRequest
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.AnomalyID) == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "anomalyId 不能为空")
		return
	}

	var timeoutNow bool
	err := a.store.With(key, true, func(sc *Scenario, fc *FaultConfig) error {
		for idx, pending := range fc.TimeoutPending {
			if pending == req.AnomalyID {
				fc.TimeoutPending = append(fc.TimeoutPending[:idx], fc.TimeoutPending[idx+1:]...)
				timeoutNow = true
				return nil
			}
		}
		if fc.TimeoutFirstSuggestion && !fc.timedOut[req.AnomalyID] {
			if fc.timedOut == nil {
				fc.timedOut = map[string]bool{}
			}
			fc.timedOut[req.AnomalyID] = true
			timeoutNow = true
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "SCENARIO_NOT_FOUND", err.Error())
		return
	}
	if timeoutNow {
		writeError(w, http.StatusGatewayTimeout, "UPSTREAM_TIMEOUT",
			"修复服务响应超时，请重试（模拟第一次调用超时）")
		return
	}

	var suggestion *Suggestion
	err = a.store.With(key, true, func(sc *Scenario, fc *FaultConfig) error {
		for _, rec := range sc.Records {
			an := findAnomaly(rec, req.AnomalyID)
			if an == nil {
				continue
			}
			if an.Suggestion != nil && an.Suggestion.FieldVersion == rec.Fields[an.Field].Version {
				suggestion = an.Suggestion
				return nil
			}
			rule, reason, ok := ruleForAnomaly(*an)
			if !ok {
				return &APIError{Code: "NO_RULE", Message: "该异常类型没有可用规则"}
			}
			fieldState := rec.Fields[an.Field]
			suggestion = &Suggestion{
				ID:             "sug-" + an.ID,
				RecordID:       rec.ID,
				Field:          an.Field,
				FieldVersion:   fieldState.Version,
				RuleID:         rule.ID,
				OriginalValue:  fieldState.Value,
				SuggestedValue: rule.Apply(fieldState.Value),
				Reason:         reason,
				CreatedAt:      time.Now(),
			}
			an.Suggestion = suggestion
			an.BindingVersion = fieldState.Version
			an.UpdatedAt = time.Now()
			sc.Evidence = append(sc.Evidence, Evidence{
				ID: "ev-" + an.ID + "-suggest", RecordID: rec.ID, Field: an.Field,
				RuleID: rule.ID, Action: "suggested",
				FromValue: fieldState.Value, ToValue: suggestion.SuggestedValue,
				Reason: reason, At: time.Now(),
			})
			return nil
		}
		return &APIError{Code: "ANOMALY_NOT_FOUND", Message: "异常不存在: " + req.AnomalyID}
	})
	if err != nil {
		if apiErr, ok := err.(*APIError); ok {
			status := http.StatusUnprocessableEntity
			if apiErr.Code == "ANOMALY_NOT_FOUND" {
				status = http.StatusNotFound
			}
			writeError(w, status, apiErr.Code, apiErr.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestion": suggestion})
}
