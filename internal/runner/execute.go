package runner

import (
	"fmt"
	"time"
)

type InvalidRequestError struct {
	Field   string
	Message string
}

func (e InvalidRequestError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

func (r *Runner) Execute(req TestRequest) (TestResult, error) {
	if !validStrategy(req.Strategy) {
		return TestResult{}, InvalidRequestError{Field: "strategy", Message: "必须是 native、anchor、measure 或 auto"}
	}
	if req.RequestID == "" {
		req.RequestID = NewRequestID()
	}
	if req.Scenario == "" {
		req.Scenario = "local-retry"
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts[req.RequestID]++
	attempt := r.attempts[req.RequestID]

	effective, capability, supported, unsupported := effectiveStrategy(req)
	now := time.Now().UTC()
	result := TestResult{
		Service: Service, ContractVersion: ContractVersion, Version: Version,
		Event: "test_result", RequestID: req.RequestID, Attempt: attempt,
		Strategy: req.Strategy, EffectiveStrategy: effective, Scenario: req.Scenario,
		Capability: capability, CapabilitySupported: supported,
		FallbackUsed:          req.Observation.FallbackUsed || effective != req.Strategy,
		FocusReturned:         req.Observation.FocusReturned,
		StatePreserved:        req.Observation.StatePreserved,
		Repositioned:          req.Observation.Repositioned,
		UnsupportedCapability: unsupported,
		CreatedAt:             now,
	}

	if req.Scenario != "steady" && attempt == 1 {
		result.Status = "retryable"
		result.Retryable = true
		result.Message = "本地联调端点首次响应被模拟为暂时不可用，请使用同一 requestId 重试"
		result.Checks = []Check{{
			Key: "transport", Status: "retryable",
			Detail: "HTTP 503；同一 requestId 重试会继续原测试而不是新建业务失败",
		}}
		r.history = append(r.history, result)
		return result, nil
	}

	if !supported {
		result.Status = "degraded"
		result.Message = unsupported + "；测量回退可用，不计为业务失败"
	} else if req.Observation.Opened {
		result.Status = "passed"
		result.Message = "策略检查通过"
	} else {
		result.Status = "failed"
		result.Message = "打开失败，前端应保留替代入口"
		if req.Observation.Failure != "" {
			result.Message += "：" + req.Observation.Failure
		}
	}
	result.OK = result.Status != "failed"
	result.Checks = buildChecks(req, effective, supported)
	r.history = append(r.history, result)
	return result, nil
}

func (r *Runner) History(limit int) []TestResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	start := len(r.history) - limit
	if start < 0 {
		start = 0
	}
	out := make([]TestResult, len(r.history)-start)
	copy(out, r.history[start:])
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
