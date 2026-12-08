// Package replay executes offline CSP violation replays against immutable
// policy versions. It supports full runs, directive-affected incremental
// runs, explicit event sets and group-scoped runs.
package replay

import (
	"context"
	"fmt"
	"time"

	"cspreplay/internal/csp"
	"cspreplay/internal/group"
	"cspreplay/internal/model"
	"cspreplay/internal/store"
)

// Request describes a replay execution.
type Request struct {
	Trigger             string      `json:"trigger"`
	Scope               store.Scope `json:"scope"`
	PolicyID            string      `json:"policyId,omitempty"`
	PreviousPolicyID    string      `json:"previousPolicyId,omitempty"`
	ChangedDirectives   []string    `json:"changedDirectives,omitempty"`
	StepDelayMS         int         `json:"stepDelayMs,omitempty"`
	TestEndpointVersion string      `json:"testEndpointVersion,omitempty"`
}

// Engine evaluates events against policies using the local CSP engine only.
type Engine struct {
	Store *store.Store
	Now   func() time.Time
}

// NewEngine creates an Engine.
func NewEngine(st *store.Store) *Engine {
	return &Engine{Store: st, Now: time.Now}
}

// PreviewAffected resolves the events that an "affected" replay would cover
// without executing it, used by the policy-update response.
func (e *Engine) PreviewAffected(req Request) ([]*model.Event, error) {
	pv, parsed, err := e.resolvePolicy(req.PolicyID)
	if err != nil {
		return nil, err
	}
	_ = pv
	var prevParsed *csp.Policy
	if req.PreviousPolicyID != "" {
		_, prevParsed, err = e.Store.PolicyText(req.PreviousPolicyID)
		if err != nil {
			return nil, fmt.Errorf("加载旧策略版本失败: %w", err)
		}
	}
	events, _, err := e.selectEvents(req, parsed, prevParsed)
	return events, err
}

const maxStepDelayMS = 5000

// Execute runs the replay and returns the finalized run record. The run is
// NOT appended to the store; the caller decides when to persist (the HTTP
// job manager appends once the run reaches a terminal state).
func (e *Engine) Execute(ctx context.Context, req Request, runID string) (*store.Run, error) {
	if req.Trigger == "" {
		req.Trigger = "manual"
	}
	if req.StepDelayMS < 0 {
		req.StepDelayMS = 0
	}
	if req.StepDelayMS > maxStepDelayMS {
		req.StepDelayMS = maxStepDelayMS
	}

	pv, parsed, err := e.resolvePolicy(req.PolicyID)
	if err != nil {
		return nil, err
	}

	var prevParsed *csp.Policy
	if req.PreviousPolicyID != "" {
		_, prevParsed, err = e.Store.PolicyText(req.PreviousPolicyID)
		if err != nil {
			return nil, fmt.Errorf("加载旧策略版本失败: %w", err)
		}
	}

	events, affectedWhy, err := e.selectEvents(req, parsed, prevParsed)
	if err != nil {
		return nil, err
	}

	now := e.Now().UTC()
	run := &store.Run{
		ID:                  runID,
		Trigger:             req.Trigger,
		Status:              "running",
		CreatedAt:           now.Format(timestampLayout),
		StartedAt:           now.Format(timestampLayout),
		PolicyID:            pv.ID,
		PolicyRevision:      pv.Revision,
		Scope:               req.Scope,
		ChangedDirectives:   append([]string(nil), req.ChangedDirectives...),
		Results:             []*store.Verdict{},
		TestEndpointVersion: req.TestEndpointVersion,
		StepDelayMS:         req.StepDelayMS,
	}
	if run.ID == "" {
		run.ID = store.NewID("run")
	}

	for _, ev := range events {
		if err := ctx.Err(); err != nil {
			run.Status = "canceled"
			run.Canceled = true
			run.Error = "回放已被关闭/取消，终止处理后续事件"
			run.FinishedAt = e.Now().UTC().Format(timestampLayout)
			return run, nil
		}
		if req.StepDelayMS > 0 {
			select {
			case <-ctx.Done():
				run.Status = "canceled"
				run.Canceled = true
				run.Error = "回放已被关闭/取消"
				run.FinishedAt = e.Now().UTC().Format(timestampLayout)
				return run, nil
			case <-time.After(time.Duration(req.StepDelayMS) * time.Millisecond):
			}
		}
		v := e.evaluateOne(ev, pv, parsed, affectedWhy[ev.ID], req.TestEndpointVersion)
		run.Results = append(run.Results, v)
	}

	if ctx.Err() != nil {
		run.Status = "canceled"
		run.Canceled = true
		run.Error = "回放已被关闭/取消，迟到结果不再写入"
	} else {
		run.Status = "completed"
	}
	run.FinishedAt = e.Now().UTC().Format(timestampLayout)
	return run, nil
}

func (e *Engine) resolvePolicy(id string) (*store.PolicyVersion, *csp.Policy, error) {
	var pv *store.PolicyVersion
	if id != "" {
		var ok bool
		pv, ok = e.Store.PolicyVersion(id)
		if !ok {
			return nil, nil, fmt.Errorf("策略版本不存在: %s", id)
		}
	} else {
		pv = e.Store.CurrentPolicy()
	}
	p, err := csp.Parse(pv.Text)
	if err != nil {
		return nil, nil, fmt.Errorf("策略版本 %s 无法解析: %w", pv.ID, err)
	}
	return pv, p, nil
}

// selectEvents resolves the scope to concrete events and records why each
// event was included for affected runs.
func (e *Engine) selectEvents(req Request, newP, oldP *csp.Policy) ([]*model.Event, map[string]string, error) {
	all := e.Store.Events()
	why := map[string]string{}
	switch req.Scope.Kind {
	case "", "all":
		return all, why, nil
	case "events":
		want := map[string]bool{}
		for _, id := range req.Scope.EventIDs {
			want[id] = true
		}
		var out []*model.Event
		for _, ev := range all {
			if want[ev.ID] {
				out = append(out, ev)
				why[ev.ID] = "显式选择"
			}
		}
		return out, why, nil
	case "group":
		if !group.ValidDimension(req.Scope.Dimension) {
			return nil, why, fmt.Errorf("未知分组维度: %s", req.Scope.Dimension)
		}
		var out []*model.Event
		for _, ev := range all {
			if group.Key(req.Scope.Dimension, ev) == req.Scope.Key {
				out = append(out, ev)
				why[ev.ID] = fmt.Sprintf("分组 %s=%s", req.Scope.Dimension, req.Scope.Key)
			}
		}
		return out, why, nil
	case "affected":
		changed := map[string]bool{}
		for _, d := range req.ChangedDirectives {
			changed[normalizeDirective(d)] = true
		}
		var out []*model.Event
		for _, ev := range all {
			hit := affectedReason(ev, newP, oldP, changed)
			if hit != "" {
				out = append(out, ev)
				why[ev.ID] = hit
			}
		}
		return out, why, nil
	default:
		return nil, why, fmt.Errorf("未知回放范围: %s", req.Scope.Kind)
	}
}

func affectedReason(ev *model.Event, newP, oldP *csp.Policy, changed map[string]bool) string {
	d := normalizeDirective(ev.Directive)
	// Direct directive-name hit (event's own directive changed).
	if changed[d] {
		return "指令 " + d + " 已修改"
	}
	newGov := csp.GoverningDirective(newP, d)
	if changed[newGov] {
		return "生效指令 " + newGov + " 已修改（" + d + " 走兜底链）"
	}
	if oldP != nil {
		oldGov := csp.GoverningDirective(oldP, d)
		if changed[oldGov] {
			return "原生效指令 " + oldGov + " 已修改"
		}
	}
	// A changed default-src affects every event whose chain lands on it.
	if changed["default-src"] {
		if newGov == "default-src" || (oldP != nil && csp.GoverningDirective(oldP, d) == "default-src") {
			return "default-src 兜底策略已修改"
		}
	}
	return ""
}

func normalizeDirective(d string) string {
	return csp.CanonicalToken(d) // directive names are plain lower-case tokens
}

func (e *Engine) evaluateOne(ev *model.Event, pv *store.PolicyVersion, p *csp.Policy, why, endpointVer string) *store.Verdict {
	checkedAt := e.Now().UTC().Format(timestampLayout)
	v := &store.Verdict{
		EventID:          ev.ID,
		PolicyID:         pv.ID,
		PolicyRevision:   pv.Revision,
		ChangedDirective: why,
		CheckedAt:        checkedAt,
		TestEndpointVer:  endpointVer,
	}
	defer func() {
		if r := recover(); r != nil {
			v.Decision = csp.DecisionError
			v.Allowed = false
			v.Reason = fmt.Sprintf("回放评估异常: %v", r)
		}
	}()
	res := csp.Evaluate(p, csp.Input{
		Directive:  ev.Directive,
		PageURI:    ev.PageURI,
		BlockedURI: ev.BlockedURI,
	})
	v.Decision = res.Decision
	v.Allowed = res.Allowed
	v.GoverningDirective = res.GoverningDirective
	v.MatchedSource = res.MatchedSource
	v.Reason = res.Reason
	v.ResolvedURI = res.ResolvedURI
	return v
}
