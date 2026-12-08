package negotiation

import (
	"sort"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	mu         sync.RWMutex
	requests   map[string]*Request
	provider   Provider
	sem        chan struct{}
	baseDelay  time.Duration
	maxDelay   time.Duration
	defaultMax int
	now        func() time.Time
}

type Option func(*Manager)

func WithConcurrency(limit int) Option {
	return func(m *Manager) {
		if limit > 0 {
			m.sem = make(chan struct{}, limit)
		}
	}
}

func WithRetryBackoff(base, max time.Duration) Option {
	return func(m *Manager) {
		if base > 0 {
			m.baseDelay = base
		}
		if max > 0 {
			m.maxDelay = max
		}
	}
}

func WithDefaultMaxAttempts(attempts int) Option {
	return func(m *Manager) {
		if attempts > 0 && attempts <= 10 {
			m.defaultMax = attempts
		}
	}
}

func WithClock(now func() time.Time) Option {
	return func(m *Manager) { m.now = now }
}

func NewManager(provider Provider, options ...Option) *Manager {
	m := &Manager{
		requests:   make(map[string]*Request),
		provider:   provider,
		sem:        make(chan struct{}, 16),
		baseDelay:  20 * time.Millisecond,
		maxDelay:   250 * time.Millisecond,
		defaultMax: 3,
		now:        time.Now,
	}
	for _, option := range options {
		option(m)
	}
	return m
}

func (m *Manager) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

func (m *Manager) Create(input CreateInput) (*Request, error) {
	input.ID = trimSpace(input.ID)
	if input.ID == "" {
		input.ID = NewRequestID()
	}
	input.HostSessionID = trimSpace(input.HostSessionID)
	input.PluginInstanceID = trimSpace(input.PluginInstanceID)
	input.Source.ID = trimSpace(input.Source.ID)
	input.Source.Label = trimSpace(input.Source.Label)
	input.Source.Origin = trimSpace(input.Source.Origin)
	input.Target.ID = trimSpace(input.Target.ID)
	input.Target.Label = trimSpace(input.Target.Label)
	input.Target.Origin = trimSpace(input.Target.Origin)

	if input.HostSessionID == "" || input.PluginInstanceID == "" {
		return nil, NewAPIError(CodeInvalidRequest, "hostSessionId and pluginInstanceId are required")
	}
	if input.Source.ID == "" || input.Target.ID == "" || input.Source.Label == "" || input.Target.Label == "" {
		return nil, NewAPIError(CodeInvalidRequest, "source and target regions must include id and label")
	}
	if input.Direction != DirectionCopy && input.Direction != DirectionRead {
		return nil, NewAPIError(CodeInvalidRequest, "direction must be copy or read")
	}
	formats, err := NormalizeFormats(input.Formats)
	if err != nil {
		return nil, err
	}
	input.Formats = formats
	if input.MaxAttempts <= 0 {
		input.MaxAttempts = m.defaultMax
	}
	if input.MaxAttempts > 10 {
		input.MaxAttempts = 10
	}
	classKey := ComputeClassKey(input.Source, input.Target, input.Direction, input.Formats)

	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.requests[input.ID]; ok {
		existing.mu.Lock()
		defer existing.mu.Unlock()
		if !sameBinding(input, CreateInput{
			ID: existing.ID, HostSessionID: existing.HostSessionID, PluginInstanceID: existing.PluginInstanceID,
			Source: existing.Source, Target: existing.Target, Direction: existing.Direction,
			Formats: append([]string(nil), existing.Formats...), Automatic: existing.Automatic,
		}) {
			return nil, NewAPIError(CodeIdentityConflict, "requestId is already bound to a different source, target, format, or identity")
		}
		return existing.cloneLocked(), nil
	}

	now := m.clock()
	request := &Request{
		ID:               input.ID,
		HostSessionID:    input.HostSessionID,
		PluginInstanceID: input.PluginInstanceID,
		Source:           input.Source,
		Target:           input.Target,
		Direction:        input.Direction,
		Formats:          append([]string(nil), input.Formats...),
		ClassKey:         classKey,
		Automatic:        input.Automatic,
		Status:           StatusCreated,
		MaxAttempts:      input.MaxAttempts,
		CreatedAt:        now,
		UpdatedAt:        now,
		Events: []Event{{
			At: now, Type: "created", Message: "request identity bound to source, target, formats, and plugin instance",
		}},
		mu: &sync.Mutex{},
	}
	m.requests[request.ID] = request
	return request.cloneLocked(), nil
}

func (m *Manager) Get(id string) (*Request, error) {
	request, err := m.require(id)
	if err != nil {
		return nil, err
	}
	request.mu.Lock()
	defer request.mu.Unlock()
	return request.cloneLocked(), nil
}

func (m *Manager) List(hostSessionID string) []*Request {
	m.mu.RLock()
	requests := make([]*Request, 0, len(m.requests))
	for _, request := range m.requests {
		if hostSessionID != "" && request.HostSessionID != hostSessionID {
			continue
		}
		requests = append(requests, request)
	}
	m.mu.RUnlock()
	sort.Slice(requests, func(i, j int) bool { return requests[i].CreatedAt.Before(requests[j].CreatedAt) })
	result := make([]*Request, 0, len(requests))
	for _, request := range requests {
		request.mu.Lock()
		result = append(result, request.cloneLocked())
		request.mu.Unlock()
	}
	return result
}

func (m *Manager) Deny(id, reason string) (*Request, error) {
	request, err := m.require(id)
	if err != nil {
		return nil, err
	}
	request.mu.Lock()
	defer request.mu.Unlock()
	if request.Status != StatusCreated {
		return nil, NewAPIError(CodeTerminal, "only an unconfirmed request can be denied")
	}
	now := m.clock()
	request.Status = StatusDenied
	request.CancelReason = reason
	request.UpdatedAt = now
	request.Events = append(request.Events, Event{At: now, Type: "denied", Message: reason})
	return request.cloneLocked(), nil
}

func (m *Manager) Cancel(id, reason string) (*Request, error) {
	request, err := m.require(id)
	if err != nil {
		return nil, err
	}
	request.mu.Lock()
	if isTerminalStatus(request.Status) && request.Status != StatusCanceled {
		request.mu.Unlock()
		return nil, NewAPIError(CodeTerminal, "only unfinished requests can be canceled")
	}
	now := m.clock()
	request.Status = StatusCanceled
	request.CancelReason = reason
	request.UpdatedAt = now
	request.Events = append(request.Events, Event{At: now, Type: "canceled", Message: reason})
	cancel := request.cancel
	request.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	request.mu.Lock()
	defer request.mu.Unlock()
	return request.cloneLocked(), nil
}

func (m *Manager) require(id string) (*Request, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	request, ok := m.requests[id]
	if !ok {
		return nil, NewAPIError(CodeNotFound, "no negotiation request with id "+id)
	}
	return request, nil
}

func isTerminalStatus(status Status) bool {
	return status == StatusSucceeded || status == StatusFailed || status == StatusCanceled || status == StatusDenied
}

func trimSpace(value string) string {
	return strings.TrimSpace(value)
}
