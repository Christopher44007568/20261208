package a11ysummary

import (
	"context"
	"fmt"
	"time"
)

// Resolution is the outcome of resolving one requested version through the
// accessible summary flow, including the wait-for-refill trace.
type Resolution struct {
	Payload *Payload `json:"payload"`
	Summary *Summary `json:"summary"`
	Events  []Event  `json:"events"`
	Waited  bool     `json:"waited"`
}

// Resolver fetches simulator payloads and merges accessible summaries. When
// dependency records are missing (their source object was deleted), it waits
// for the refill notification and re-requests the payload — it never returns
// early and never fabricates default values.
type Resolver struct {
	sim *Simulator
}

// NewResolver builds a resolver over a simulator.
func NewResolver(sim *Simulator) *Resolver {
	return &Resolver{sim: sim}
}

// Resolve fetches the requested version and merges the summary for state.
// If the payload reports missing dependencies it blocks until the simulator
// notifies a refill, then refetches. ctx cancels the wait independently.
func (r *Resolver) Resolve(ctx context.Context, version string, state SelectionState) (*Resolution, error) {
	res := &Resolution{}
	state.Version = version
	traceStart := r.sim.EventCount()

	payload, err := r.sim.Fetch(ctx, version, FetchOptions{})
	if err != nil {
		return nil, err
	}

	for len(payload.MissingDependencies) > 0 {
		missing := payload.MissingDependencies
		r.sim.Record(Event{
			At: time.Now(), Kind: "fetched", Version: version,
			Detail:  fmt.Sprintf("items=%d missing=%d", payload.TotalItems, len(missing)),
			Missing: missing,
		})
		res.Waited = true
		notify := r.sim.NotifyChannel()
		for _, md := range missing {
			r.sim.Record(Event{
				At: time.Now(), Kind: "waiting", Version: version,
				Ref:    md.Kind + ":" + md.OwnerID,
				Detail: "依赖记录缺失，只能等待补齐，不伪造默认值",
			})
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("simulator: request canceled independently: %w", ctx.Err())
		case <-notify:
		}
		r.sim.Record(Event{
			At: time.Now(), Kind: "notified", Version: version,
			Detail: "收到依赖补齐通知，重新请求版本载荷",
		})
		payload, err = r.sim.Refetch(ctx, version, FetchOptions{})
		if err != nil {
			return nil, err
		}
		r.sim.Record(Event{
			At: time.Now(), Kind: "refetched", Version: version,
			Detail: fmt.Sprintf("missing=%d revision=%d", len(payload.MissingDependencies), payload.Revision),
		})
	}

	res.Payload = payload
	res.Summary = MergeSummary(payload, state)
	r.sim.Record(Event{
		At: time.Now(), Kind: "resolved", Version: version,
		Detail: fmt.Sprintf("status=%s signature=%s", res.Summary.Status, res.Summary.Signature),
	})
	res.Events = r.sim.EventsSince(traceStart)
	return res, nil
}
