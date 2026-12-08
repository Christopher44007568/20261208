package stub

import (
	"sync"
	"time"
)

const (
	ModeHealthy = "healthy"
	ModeFailure = "failure"
)

type State struct {
	Mode         string    `json:"mode"`
	Label        string    `json:"label"`
	Message      string    `json:"message"`
	Code         string    `json:"code,omitempty"`
	Retryable    bool      `json:"retryable"`
	UpdatedAt    time.Time `json:"updatedAt"`
	FailureCount int       `json:"failureCount"`
}

type Manager struct {
	mu           sync.RWMutex
	mode         string
	failureCount int
	updatedAt    time.Time
}

func New(initial string) *Manager {
	if initial != ModeFailure {
		initial = ModeHealthy
	}
	return &Manager{mode: initial, updatedAt: time.Now()}
}

func (m *Manager) State() State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stateLocked()
}

func (m *Manager) stateLocked() State {
	state := State{Mode: m.mode, UpdatedAt: m.updatedAt, FailureCount: m.failureCount}
	if m.mode == ModeFailure {
		state.Label = "失败响应"
		state.Message = "Go 接口桩已切换为失败响应（HTTP 503），客户端可在切换健康后本地重试。"
		state.Code = "BUILDER_STUB_FAILURE"
		state.Retryable = true
	} else {
		state.Label = "健康响应"
		state.Message = "Go 接口桩返回健康响应。"
		state.Retryable = false
	}
	return state
}

func (m *Manager) SetMode(mode string) State {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mode != ModeFailure {
		mode = ModeHealthy
	}
	m.mode = mode
	m.updatedAt = time.Now()
	return m.stateLocked()
}

func (m *Manager) Fail() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mode != ModeFailure {
		return false
	}
	m.failureCount++
	m.updatedAt = time.Now()
	return true
}

func (m *Manager) Reset() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = ModeHealthy
	m.failureCount = 0
	m.updatedAt = time.Now()
	return m.stateLocked()
}
