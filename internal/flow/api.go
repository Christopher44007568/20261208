package flow

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// API 物料流程分支编辑器的 mock REST API
type API struct {
	Store *Store
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

// Routes 注册所有 API 路由
func (a *API) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/flows", a.handleFlows)
	mux.HandleFunc("/api/flows/", a.handleFlowByID)
	mux.HandleFunc("/api/materials", a.handleMaterials)
	mux.HandleFunc("/api/records", a.handleRecords)
	mux.HandleFunc("/api/records/", a.handleRecordByID)
	mux.HandleFunc("/api/mock/seed", a.handleSeed)
	return mux
}

func (a *API) handleFlows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.Store.mu.RLock()
	defer a.Store.mu.RUnlock()
	out := []*Flow{}
	for _, f := range a.Store.Flows {
		out = append(out, f)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) handleMaterials(w http.ResponseWriter, r *http.Request) {
	a.Store.mu.RLock()
	defer a.Store.mu.RUnlock()
	out := []*Material{}
	for _, m := range a.Store.Materials {
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleFlowByID 分发 /api/flows/{id}/... 子路由
func (a *API) handleFlowByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/flows/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeErr(w, http.StatusNotFound, "flow id required")
		return
	}
	flowID := parts[0]
	sub := ""
	if len(parts) > 1 {
		sub = parts[1]
	}
	switch sub {
	case "":
		a.handleFlowDetail(w, r, flowID)
	case "inventory":
		a.handleInventory(w, r, flowID)
	case "substitute":
		a.handleSubstitute(w, r, flowID)
	case "rollback":
		a.handleRollback(w, r, flowID)
	case "branch":
		a.handleBranchProcess(w, r, flowID)
	default:
		writeErr(w, http.StatusNotFound, "unknown sub-resource: "+sub)
	}
}

// handleFlowDetail GET 流程详情；?version=N 查看历史版本（只读）
func (a *API) handleFlowDetail(w http.ResponseWriter, r *http.Request, flowID string) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.Store.mu.RLock()
	defer a.Store.mu.RUnlock()
	f, ok := a.Store.Flows[flowID]
	if !ok {
		writeErr(w, http.StatusNotFound, ErrFlowNotFound.Error())
		return
	}
	if vs := r.URL.Query().Get("version"); vs != "" {
		n, err := strconv.Atoi(vs)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid version")
			return
		}
		for _, v := range f.Versions {
			if v.Version == n {
				writeJSON(w, http.StatusOK, map[string]any{
					"flow": f.ID, "viewing": v, "activeVersion": f.ActiveVersion,
					"readonly": n != f.ActiveVersion,
				})
				return
			}
		}
		writeErr(w, http.StatusNotFound, ErrVersionNotFound.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (a *API) handleInventory(w http.ResponseWriter, r *http.Request, flowID string) {
	calc, err := a.Store.Calc(flowID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"calc":      calc,
		"inventory": SortedInventory(calc.Inventory),
	})
}

// handleSubstitute POST 替换可替代料：进入新版本，只重算受影响库存与产出
func (a *API) handleSubstitute(w http.ResponseWriter, r *http.Request, flowID string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		NodeID   string `json:"nodeId"`
		AltIndex int    `json:"altIndex"`
		Source   string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if body.Source == "" {
		body.Source = "ui-editor"
	}
	nv, calc, err := a.Store.Substitute(flowID, body.NodeID, body.AltIndex, body.Source)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":         nv,
		"calc":            calc,
		"inventory":       SortedInventory(calc.Inventory),
		"affectedNodeIds": calc.AffectedIDs,
	})
}

// handleRollback POST 回滚到指定版本：恢复库存计算，不删除历史
func (a *API) handleRollback(w http.ResponseWriter, r *http.Request, flowID string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Version int `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	calc, err := a.Store.Rollback(flowID, body.Version)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"calc":      calc,
		"inventory": SortedInventory(calc.Inventory),
	})
}

// handleBranchProcess POST 处理物料流程分支：来源、版本、失败节点缺一不可
func (a *API) handleBranchProcess(w http.ResponseWriter, r *http.Request, flowID string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req BranchProcessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if missing := req.Validate(); len(missing) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":   "来源、版本、失败节点缺一不可",
			"missing": missing,
		})
		return
	}
	a.Store.mu.RLock()
	f, ok := a.Store.Flows[flowID]
	a.Store.mu.RUnlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ErrFlowNotFound.Error())
		return
	}
	found := false
	for _, v := range f.Versions {
		if v.Version == req.Version {
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, ErrVersionNotFound.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"processed":  true,
		"flowId":     flowID,
		"source":     req.Source,
		"version":    req.Version,
		"failedNode": req.FailedNode,
		"action":     req.Action,
	})
}

// handleRecords GET 已完成处理记录列表（只读）
func (a *API) handleRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.Store.mu.RLock()
	defer a.Store.mu.RUnlock()
	flowID := r.URL.Query().Get("flowId")
	out := []*Record{}
	for _, rec := range a.Store.Records {
		if flowID == "" || rec.FlowID == flowID {
			out = append(out, rec)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRecordByID 已完成记录不可删除、不可修改
func (a *API) handleRecordByID(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodDelete, http.MethodPut, http.MethodPatch:
		writeErr(w, http.StatusMethodNotAllowed, ErrRecordImmutable.Error())
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleSeed POST 重新生成 mock 边界数据（固定种子，可重复测试）
func (a *API) handleSeed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	seed := int64(42)
	if s := r.URL.Query().Get("seed"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			seed = n
		}
	}
	SeedMock(a.Store, seed)
	writeJSON(w, http.StatusOK, map[string]any{"seeded": true, "seed": seed})
}
