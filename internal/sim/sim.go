// Package sim implements the storage-degradation simulator core.
//
// It models a flaky storage endpoint used by the local storage capability
// bench: latency/timeouts, resends with the same idempotency key, quota and
// privacy-mode rejections. Every HTTP attempt is recorded so the bench can
// compare what the client believed against what the server actually stored.
package sim

import (
	"encoding/json"
	"sync"
	"time"
)

// Fault modes understood by the simulator.
const (
	ModeOK            = "ok"
	ModeTimeoutOnce   = "timeout-once"   // first request for a key is slow (write lands), resend is fast
	ModeTimeoutAlways = "timeout-always" // every request is slow beyond the client timeout
	ModeFlaky503      = "flaky-503"      // first FailAttempts requests fail fast with 503
	ModeQuota         = "quota"          // storage quota exhausted -> 507
	ModePrivacy       = "privacy"        // privacy mode disables storage -> 503
	ModeError         = "error"          // plain server error -> 500
)

// Error codes returned in the JSON error envelope.
const (
	CodeQuota     = "QUOTA_EXCEEDED"
	CodePrivacy   = "STORAGE_DISABLED"
	CodeTransient = "SIM_TRANSIENT"
	CodeInternal  = "SIM_INTERNAL"
)

// Fault configures injected degradation. Scope "global" applies to every key;
// Scope "key" applies only to Key and takes precedence over the global rule.
type Fault struct {
	Scope        string `json:"scope"`
	Key          string `json:"key,omitempty"`
	Mode         string `json:"mode"`
	DelayMS      int    `json:"delayMs,omitempty"`
	FailAttempts int    `json:"failAttempts,omitempty"`
}

// WriteRequest is the body of POST /api/sim/write.
type WriteRequest struct {
	IdempotencyKey string          `json:"idempotencyKey"`
	Key            string          `json:"key"`
	Value          json.RawMessage `json:"value,omitempty"`
}

// Item is the server-side authoritative stored value.
type Item struct {
	Key            string          `json:"key"`
	Value          json.RawMessage `json:"value"`
	IdempotencyKey string          `json:"idempotencyKey"`
	Revision       int             `json:"revision"`
	AppliedAt      time.Time       `json:"appliedAt"`
}

// RequestLogEntry is one observed HTTP attempt, including resends.
type RequestLogEntry struct {
	Seq            int       `json:"seq"`
	IdempotencyKey string    `json:"idempotencyKey"`
	Key            string    `json:"key"`
	Attempt        int       `json:"attempt"`
	FaultMode      string    `json:"faultMode"`
	DelayMS        int       `json:"delayMs"`
	Outcome        string    `json:"outcome"`
	Applied        bool      `json:"applied"`
	At             time.Time `json:"at"`
}

// WriteResult is the processed result of one write attempt.
type WriteResult struct {
	OK         bool              `json:"ok"`
	Replay     bool              `json:"replay,omitempty"`
	Attempt    int               `json:"attempt"`
	Seq        int               `json:"seq"`
	Item       *Item             `json:"item,omitempty"`
	Code       string            `json:"code,omitempty"`
	Message    string            `json:"message,omitempty"`
	HTTPStatus int               `json:"-"`
	Attempts   []RequestLogEntry `json:"-"`
}

// FaultConfig is the current fault rule set.
type FaultConfig struct {
	Global Fault            `json:"global"`
	Keys   map[string]Fault `json:"keys"`
}

// Stats summarizes the experiment state.
type Stats struct {
	Items          int `json:"items"`
	Requests       int `json:"requests"`
	AppliedWrites  int `json:"appliedWrites"`
	DedupedResends int `json:"dedupedResends"`
	RejectedWrites int `json:"rejectedWrites"`
}

// State is the full observable simulator state used for difference locating.
type State struct {
	Items    []Item            `json:"items"`
	Requests []RequestLogEntry `json:"requests"`
	Faults   FaultConfig       `json:"faults"`
	Stats    Stats             `json:"stats"`
}

// Sim is the goroutine-safe degradation simulator.
type Sim struct {
	mu        sync.Mutex
	sleeper   func(time.Duration)
	now       func() time.Time
	seq       int
	items     map[string]*Item
	idem      map[string]string // idempotency key -> stored item key
	idemCount map[string]int    // observed requests per idempotency key
	keyHits   map[string]int    // observed requests per storage key
	requests  []RequestLogEntry
	global    Fault
	keyFaults map[string]Fault
	stats     Stats
}

// New creates a simulator with healthy defaults.
func New() *Sim {
	return &Sim{
		sleeper:   time.Sleep,
		now:       time.Now,
		items:     make(map[string]*Item),
		idem:      make(map[string]string),
		idemCount: make(map[string]int),
		keyHits:   make(map[string]int),
		keyFaults: make(map[string]Fault),
	}
}

// SetSleeper replaces the delay function (used by tests).
func (s *Sim) SetSleeper(fn func(time.Duration)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn != nil {
		s.sleeper = fn
	}
}

// ConfigureFault installs a global or per-key fault rule.
func (s *Sim) ConfigureFault(f Fault) FaultConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	f = normalizeFault(f)
	if f.Scope == "key" && f.Key != "" {
		s.keyFaults[f.Key] = f
	} else {
		f.Scope = "global"
		f.Key = ""
		s.global = f
	}
	return s.faultsLocked()
}

// ClearFaults removes the named key rule, or every rule when key is empty.
func (s *Sim) ClearFaults(key string) FaultConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key != "" {
		delete(s.keyFaults, key)
	} else {
		s.global = Fault{Scope: "global", Mode: ModeOK}
		s.keyFaults = make(map[string]Fault)
	}
	return s.faultsLocked()
}

// Reset clears all experiment data and fault rules.
func (s *Sim) Reset() State {
	s.mu.Lock()
	s.seq = 0
	s.items = make(map[string]*Item)
	s.idem = make(map[string]string)
	s.idemCount = make(map[string]int)
	s.keyHits = make(map[string]int)
	s.requests = nil
	s.global = Fault{Scope: "global", Mode: ModeOK}
	s.keyFaults = make(map[string]Fault)
	s.stats = Stats{}
	state := s.stateLocked()
	s.mu.Unlock()
	return state
}

// Snapshot returns a copy of the current state.
func (s *Sim) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

func (s *Sim) faultsLocked() FaultConfig {
	keys := make(map[string]Fault, len(s.keyFaults))
	for k, f := range s.keyFaults {
		keys[k] = f
	}
	g := s.global
	if g.Mode == "" {
		g = Fault{Scope: "global", Mode: ModeOK}
	}
	return FaultConfig{Global: g, Keys: keys}
}

func (s *Sim) stateLocked() State {
	items := make([]Item, 0, len(s.items))
	for _, it := range s.items {
		items = append(items, *it)
	}
	reqs := make([]RequestLogEntry, len(s.requests))
	copy(reqs, s.requests)
	stats := s.stats
	stats.Items = len(s.items)
	stats.Requests = len(s.requests)
	return State{Items: items, Requests: reqs, Faults: s.faultsLocked(), Stats: stats}
}

func normalizeFault(f Fault) Fault {
	if f.Mode == "" {
		f.Mode = ModeOK
	}
	if f.Scope != "key" {
		f.Scope = "global"
	}
	if f.DelayMS < 0 {
		f.DelayMS = 0
	}
	if f.FailAttempts < 0 {
		f.FailAttempts = 0
	}
	return f
}
