package proxy

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"facetexplorer/internal/facet"
)

type exploreRequest struct {
	Conditions []facet.Condition `json:"conditions"`
	Fault      string            `json:"fault"`
	Snapshot   string            `json:"snapshot"`
}

func (p *Proxy) handleExplore(w http.ResponseWriter, r *http.Request) {
	meta := p.meta()

	var conds []facet.Condition
	fault, snapshotID := "", ""
	switch r.Method {
	case http.MethodGet:
		query := r.URL.Query()
		parsed, err := parseConditionTokens(query["c"])
		if err != nil {
			code := "malformed_condition"
			if errors.Is(err, facet.ErrInvalidMode) {
				code = "invalid_mode"
			}
			writeError(w, http.StatusBadRequest, errorDetail{
				Code: code, Reason: "条件参数无法解析：" + err.Error(),
			}, meta)
			return
		}
		conds, fault, snapshotID = parsed, query.Get("fault"), query.Get("snapshot")
	case http.MethodPost:
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, errorDetail{
				Code: "unreadable_body", Reason: "无法读取请求体：" + err.Error(),
			}, meta)
			return
		}
		var req exploreRequest
		if len(body) > 0 {
			if err := json.Unmarshal(body, &req); err != nil {
				writeError(w, http.StatusBadRequest, errorDetail{
					Code: "invalid_json", Reason: "POST 体不是合法 JSON：" + err.Error(),
				}, meta)
				return
			}
		}
		conds, fault, snapshotID = req.Conditions, req.Fault, req.Snapshot
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, errorDetail{
			Code: "method_not_allowed", Reason: "仅支持 GET 或 POST /api/explore。",
		}, meta)
		return
	}

	if snapshotID != "" && snapshotID != p.snapshot.ID {
		writeError(w, http.StatusNotFound, errorDetail{
			Code: "unknown_snapshot",
			Reason: "未知快照「" + snapshotID + "」；本代理当前只下发快照「" + p.snapshot.ID +
				"」（digest " + p.snapshot.Digest + "），分面计数与结果均来自该快照。",
			Retryable: false,
		}, meta)
		return
	}

	if status, detail, active := faultResponse(fault); active {
		writeError(w, status, detail, meta)
		return
	}

	payload, err := facet.Explore(p.snapshot, conds)
	if err != nil {
		writeFacetError(w, err, meta)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Payload: payload, requestMeta: meta})
}

// faultResponse turns the explicit mock fault selector into a structured
// upstream-style exception. The proxy never pretends a failure is an empty
// result: the explorer receives a reason it can render and a retry path.
func faultResponse(fault string) (int, errorDetail, bool) {
	switch fault {
	case "", "none", "normal":
		return 0, errorDetail{}, false
	case "upstream":
		return http.StatusBadGateway, errorDetail{
			Code: "mock_upstream_failure",
			Reason: "请求代理向分面上游拉取模拟快照时失败（故障注入 fault=upstream）：" +
				"上游馈源 facet-feed 返回 503 Service Unavailable。代理已中止本次下发，" +
				"未生成渲染载荷；请重试或将代理故障切换回 normal。",
			Source:    "mock-upstream:facet-feed",
			Retryable: true,
			Details:   map[string]any{"fault": fault, "simulated": true, "upstream_status": 503},
		}, true
	case "timeout":
		return http.StatusGatewayTimeout, errorDetail{
			Code: "mock_upstream_timeout",
			Reason: "请求代理等待分面上游响应超时（故障注入 fault=timeout，模拟阈值 2000ms）：" +
				"快照载荷未在时限内返回；代理返回明确的超时原因，而不是空白结果。",
			Source:    "mock-upstream:facet-feed",
			Retryable: true,
			Details:   map[string]any{"fault": fault, "simulated": true, "timeoutMs": 2000},
		}, true
	case "badpayload":
		return http.StatusBadGateway, errorDetail{
			Code: "mock_upstream_bad_payload",
			Reason: "上游返回的模拟载荷未通过可直接渲染契约校验（故障注入 fault=badpayload：" +
				"缺少顶层 facets 字段），请求代理拒绝把不可渲染的载荷下发给分面结果探索器。",
			Source:    "mock-upstream:payload-validator",
			Retryable: true,
			Details:   map[string]any{"fault": fault, "simulated": true, "missing": []string{"facets"}},
		}, true
	default:
		return http.StatusBadRequest, errorDetail{
			Code:      "unknown_fault",
			Reason:    "未知的故障注入类型「" + fault + "」；支持：upstream、timeout、badpayload。",
			Retryable: false,
		}, true
	}
}

func writeFacetError(w http.ResponseWriter, err error, meta requestMeta) {
	var conditionErr *facet.ConditionError
	if errors.As(err, &conditionErr) {
		details := map[string]any{}
		if conditionErr.Condition != nil {
			details["condition"] = conditionErr.Condition
		}
		writeError(w, http.StatusBadRequest, errorDetail{
			Code: conditionErr.Code, Reason: conditionErr.Reason, Retryable: false, Details: details,
		}, meta)
		return
	}
	var validationErr *facet.ValidationError
	if errors.As(err, &validationErr) {
		writeError(w, http.StatusNotFound, errorDetail{
			Code: validationErr.Code, Reason: validationErr.Reason, Retryable: false,
		}, meta)
		return
	}
	if errors.Is(err, facet.ErrMalformedCondition) || errors.Is(err, facet.ErrInvalidMode) {
		writeError(w, http.StatusBadRequest, errorDetail{
			Code: "malformed_condition", Reason: "条件参数无法解析：" + err.Error(),
		}, meta)
		return
	}
	writeError(w, http.StatusInternalServerError, errorDetail{
		Code: "proxy_internal", Reason: "请求代理处理失败：" + err.Error(), Retryable: true,
	}, meta)
}
