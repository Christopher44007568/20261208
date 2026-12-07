package a11ysummary

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// SchemaVersion identifies the structured payload contract returned by the
// simulator and consumed by the accessible summary merger.
const SchemaVersion = "a11y-summary/v1"

// Group is a source grouping object of the large checkbox list.
type Group struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Order int    `json:"order"`
}

// Item is a single checkbox row. The list may virtualize rendering, but the
// simulator always returns the full item set so summaries can be computed
// over complete selection and exclusion sets.
type Item struct {
	ID      string `json:"id"`
	GroupID string `json:"groupId"`
	Label   string `json:"label"`
	Code    string `json:"code"`
}

// Dependency is an auxiliary record the summary depends on (here: the
// accessibility profile of a group). When the source object is deleted the
// record goes missing and the summary must wait instead of fabricating
// defaults.
type Dependency struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	OwnerID string `json:"ownerId"`
	Label   string `json:"label"`
	Ready   bool   `json:"ready"`
}

// MissingDependency records a dependency that is referenced but unavailable.
type MissingDependency struct {
	Kind    string `json:"kind"`
	OwnerID string `json:"ownerId"`
	Reason  string `json:"reason"`
}

// Payload is the structured response returned per requested version.
type Payload struct {
	SchemaVersion       string              `json:"schemaVersion"`
	Version             string              `json:"version"`
	RequestedVersion    string              `json:"requestedVersion"`
	Scenario            string              `json:"scenario"`
	Revision            int                 `json:"revision"`
	GeneratedAt         time.Time           `json:"generatedAt"`
	Groups              []Group             `json:"groups"`
	Items               []Item              `json:"items"`
	Dependencies        []Dependency        `json:"dependencies"`
	MissingDependencies []MissingDependency `json:"missingDependencies"`
	TotalItems          int                 `json:"totalItems"`
}

// groupSeed describes one of the six canonical groups.
type groupSeed struct {
	id    string
	label string
	code  string
}

var groupSeeds = []groupSeed{
	{id: "g-north", label: "华北分组", code: "north"},
	{id: "g-east", label: "华东分组", code: "east"},
	{id: "g-south", label: "华南分组", code: "south"},
	{id: "g-southwest", label: "西南分组", code: "southwest"},
	{id: "g-northwest", label: "西北分组", code: "northwest"},
	{id: "g-northeast", label: "东北分组", code: "northeast"},
}

const itemsPerGroup = 400

// Event is a simulator / resolver trace entry.
type Event struct {
	At      time.Time           `json:"at"`
	Kind    string              `json:"kind"`
	Version string              `json:"version"`
	Ref     string              `json:"ref,omitempty"`
	Detail  string              `json:"detail,omitempty"`
	Missing []MissingDependency `json:"missing,omitempty"`
}

// Simulator serves versioned structured payloads to the accessible summary
// flow. Each Fetch takes its own context so requests cancel independently.
// The "live" version can be driven by control actions (delete / refill).
type Simulator struct {
	mu          sync.Mutex
	liveDeleted map[string]bool
	notifyChans []chan struct{}
	events      []Event
	fetchDelay  time.Duration
}

// NewSimulator builds a simulator with the canonical 6x400 dataset.
func NewSimulator() *Simulator {
	return &Simulator{
		liveDeleted: make(map[string]bool),
		fetchDelay:  20 * time.Millisecond,
	}
}

// VersionDescriptor describes the static versions served by the simulator.
type VersionDescriptor struct {
	Version             string `json:"version"`
	Scenario            string `json:"scenario"`
	Revision            int    `json:"revision"`
	TotalItems          int    `json:"totalItems"`
	Groups              int    `json:"groups"`
	MissingDependencies int    `json:"missingDependencies"`
	Description         string `json:"description"`
}

// Versions lists the requestable versions.
func (s *Simulator) Versions() []VersionDescriptor {
	return []VersionDescriptor{
		{Version: "v1", Scenario: "normal", Revision: 1, TotalItems: 2400, Groups: 6, MissingDependencies: 0, Description: "完整基线：全部分组与依赖记录就绪"},
		{Version: "v2", Scenario: "missing-dependencies", Revision: 2, TotalItems: 2400, Groups: 5, MissingDependencies: 1, Description: "删除原始分组对象后：依赖记录缺失，摘要必须等待"},
		{Version: "v3", Scenario: "refilled", Revision: 3, TotalItems: 2400, Groups: 6, MissingDependencies: 0, Description: "依赖记录补齐后的完整快照"},
		{Version: "live", Scenario: "refilled", Revision: 3, TotalItems: 2400, Groups: 6, MissingDependencies: 0, Description: "可被控制动作驱动的实时版本"},
	}
}

// FetchOptions customizes a single request.
type FetchOptions struct {
	// Limit truncates the returned item list (paging); TotalItems metadata
	// still reflects the complete set.
	Limit int
}

// Fetch returns the structured payload for a requested version. The request
// is canceled independently through ctx without affecting other in-flight
// requests.
func (s *Simulator) Fetch(ctx context.Context, version string, opts FetchOptions) (*Payload, error) {
	s.record(Event{At: time.Now(), Kind: "fetch", Version: version})
	return s.fetch(ctx, version, opts)
}

// Refetch re-requests a payload after a refill notification without logging
// a new "fetch" event; the resolver logs "refetched" instead.
func (s *Simulator) Refetch(ctx context.Context, version string, opts FetchOptions) (*Payload, error) {
	return s.fetch(ctx, version, opts)
}

func (s *Simulator) fetch(ctx context.Context, version string, opts FetchOptions) (*Payload, error) {
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("simulator: request canceled independently: %w", ctx.Err())
	case <-time.After(s.fetchDelay):
	}

	s.mu.Lock()
	deleted := make(map[string]bool, len(s.liveDeleted))
	for id, gone := range s.liveDeleted {
		deleted[id] = gone
	}
	s.mu.Unlock()

	p := buildPayload(version, deleted)
	if opts.Limit > 0 && opts.Limit < len(p.Items) {
		p.Items = p.Items[:opts.Limit]
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("simulator: request canceled independently: %w", err)
	}
	return p, nil
}

// DeleteGroupProfile is a control action: it removes the source group object
// (and its accessibility profile dependency) from the live version.
func (s *Simulator) DeleteGroupProfile(version, groupID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.liveDeleted == nil {
		s.liveDeleted = make(map[string]bool)
	}
	s.liveDeleted[groupID] = true
}

// RefillGroupProfile restores a deleted source object and notifies waiters
// that missing dependency records have been refilled.
func (s *Simulator) RefillGroupProfile(version, groupID string) {
	s.mu.Lock()
	delete(s.liveDeleted, groupID)
	waiters := s.notifyChans
	s.notifyChans = nil
	s.mu.Unlock()
	for _, ch := range waiters {
		close(ch)
	}
}

// NotifyChannel returns a channel closed on the next refill notification.
func (s *Simulator) NotifyChannel() <-chan struct{} {
	ch := make(chan struct{})
	s.mu.Lock()
	s.notifyChans = append(s.notifyChans, ch)
	s.mu.Unlock()
	return ch
}

// Events returns a copy of the recorded trace.
func (s *Simulator) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, len(s.events))
	copy(out, s.events)
	return out
}

// EventCount returns the current number of recorded events; combined with
// EventsSince it lets a flow scope the trace to its own activity.
func (s *Simulator) EventCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

// EventsSince returns events recorded after the given offset.
func (s *Simulator) EventsSince(offset int) []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	if offset > len(s.events) {
		offset = len(s.events)
	}
	out := make([]Event, len(s.events)-offset)
	copy(out, s.events[offset:])
	return out
}

// Record appends an externally produced event (used by the resolver).
func (s *Simulator) Record(ev Event) {
	s.record(ev)
}

func (s *Simulator) record(ev Event) {
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.mu.Unlock()
}

// buildPayload constructs the full payload for a version. deleted marks the
// groups whose source object has been removed (v2 scenario or live control).
func buildPayload(version string, deleted map[string]bool) *Payload {
	p := &Payload{
		SchemaVersion:    SchemaVersion,
		Version:          version,
		RequestedVersion: version,
		GeneratedAt:      time.Now(),
	}
	switch version {
	case "v1":
		p.Scenario, p.Revision = "normal", 1
	case "v2":
		p.Scenario, p.Revision = "missing-dependencies", 2
		deleted = map[string]bool{"g-east": true}
	case "v3":
		p.Scenario, p.Revision = "refilled", 3
	case "live":
		p.Scenario, p.Revision = "refilled", 3
	default:
		p.Scenario, p.Revision = "normal", 1
	}

	for i, seed := range groupSeeds {
		if !deleted[seed.id] {
			p.Groups = append(p.Groups, Group{ID: seed.id, Label: seed.label, Order: i + 1})
		}
		dep := Dependency{
			ID:      "dep-profile-" + seed.id,
			Kind:    "group-profile",
			OwnerID: seed.id,
			Label:   seed.label + "·无障碍档案",
			Ready:   !deleted[seed.id],
		}
		if dep.Ready {
			p.Dependencies = append(p.Dependencies, dep)
		} else {
			p.MissingDependencies = append(p.MissingDependencies, MissingDependency{
				Kind:    "group-profile",
				OwnerID: seed.id,
				Reason:  "source-object-deleted",
			})
		}
		for n := 1; n <= itemsPerGroup; n++ {
			seq := i*itemsPerGroup + n
			p.Items = append(p.Items, Item{
				ID:      fmt.Sprintf("item-%05d", seq),
				GroupID: seed.id,
				Label:   fmt.Sprintf("清单项 %05d", seq),
				Code:    fmt.Sprintf("CHK-%s-%04d", seed.code, n),
			})
		}
	}
	p.TotalItems = len(p.Items)
	return p
}
