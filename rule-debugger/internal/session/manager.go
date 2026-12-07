package session

import (
	"errors"
	"fmt"
	"sync"

	"ruledebugger/internal/engine"
)

// Sentinel errors so the HTTP layer can map them to stable error codes.
var (
	ErrNotFound     = errors.New("任务不存在")
	ErrStaleVersion = errors.New("规则版本已变化，旧任务编号已失效，请重新发起调试")
	ErrTaskCanceled = errors.New("任务已取消，不能继续操作")
	ErrTaskFinished = errors.New("任务已结束，不能继续单步")
	ErrPausedOnly   = errors.New("只有暂停状态的任务才能继续单步")
)

// Manager owns debug sessions and the current rule-graph version.
type Manager struct {
	mu        sync.Mutex
	graph     *engine.Graph
	nextID    int64
	sessions  map[int64]*Session
	canceled  map[int64]bool
	versionOf map[int64]int
}

func NewManager(graph *engine.Graph) *Manager {
	return &Manager{
		graph:     graph,
		nextID:    1,
		sessions:  map[int64]*Session{},
		canceled:  map[int64]bool{},
		versionOf: map[int64]int{},
	}
}

// Graph returns the current rule graph. The graph itself remains immutable;
// callers must not modify its slices or maps.
func (m *Manager) Graph() *engine.Graph {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.graph
}

// Version reports the current graph version number.
func (m *Manager) Version() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.graph.Version
}

// BumpGraphVersion simulates a rule change. Every existing task id is
// invalidated; ids keep increasing and are never reused.
func (m *Manager) BumpGraphVersion() *engine.Graph {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := engine.SampleGraph(m.graph.Version + 1)
	m.graph = next
	for id := range m.sessions {
		delete(m.sessions, id)
	}
	return next
}

// Start creates a new task with a fresh monotonically increasing id.
func (m *Manager) Start(variables map[string]any, breakpoints map[string]bool) (*Session, *engine.Trace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	vars := variables
	if vars == nil {
		vars = cloneVars(m.graph.Vars)
	}
	trace, err := engine.Evaluate(m.graph, vars)
	if err != nil {
		return nil, nil, err
	}

	id := m.nextID
	m.nextID++
	bp := breakpoints
	if bp == nil {
		bp = map[string]bool{}
	}
	sess := &Session{
		ID:           id,
		GraphID:      m.graph.ID,
		GraphVersion: m.graph.Version,
		Status:       StatusRunning,
		Variables:    cloneVars(vars),
		Breakpoints:  cloneBreakpoints(bp),
		Cursor:       0,
		Trace:        trace,
	}
	sess.applyInitialPause()

	m.sessions[id] = sess
	m.canceled[id] = false
	m.versionOf[id] = m.graph.Version
	return sess, trace, nil
}

// Get loads a task after verifying it still belongs to the current version
// and has not been canceled.
func (m *Manager) Get(id int64) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.getLocked(id)
}

func (m *Manager) getLocked(id int64) (*Session, error) {
	ver, seen := m.versionOf[id]
	if !seen {
		return nil, ErrNotFound
	}
	if m.canceled[id] {
		return nil, ErrTaskCanceled
	}
	if ver != m.graph.Version {
		return nil, ErrStaleVersion
	}
	sess, ok := m.sessions[id]
	if !ok {
		return nil, ErrNotFound
	}
	return sess, nil
}

// Step advances the highlight cursor by one node.
func (m *Manager) Step(id int64) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, err := m.getLocked(id)
	if err != nil {
		return nil, err
	}
	if sess.Status == StatusFinished {
		return nil, ErrTaskFinished
	}
	if sess.Cursor >= len(sess.Trace.Steps)-1 {
		sess.Status = StatusFinished
		sess.PausedNodeID = ""
		return sess, nil
	}
	sess.Cursor++
	sess.PausedNodeID = sess.Trace.Steps[sess.Cursor].NodeID
	sess.Status = StatusPaused
	if sess.Cursor >= len(sess.Trace.Steps)-1 {
		sess.Status = StatusFinished
		sess.PausedNodeID = ""
	}
	return sess, nil
}

// Replay re-evaluates the graph with edited variables. The old trace is
// replaced and stale highlights are cleared by resetting the cursor; the
// paused node is kept when it still exists on the new path.
func (m *Manager) Replay(id int64, variables map[string]any) (*Session, *engine.Trace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, err := m.getLocked(id)
	if err != nil {
		return nil, nil, err
	}

	trace, err := engine.Evaluate(m.graph, variables)
	if err != nil {
		return nil, nil, err
	}

	previousPause := sess.PausedNodeID
	sess.Variables = cloneVars(variables)
	sess.Trace = trace
	sess.Cursor = 0
	sess.ReplayCount++
	sess.Status = StatusRunning
	sess.PausedNodeID = ""
	sess.applyInitialPause()

	if sess.PausedNodeID == "" && previousPause != "" {
		for _, step := range trace.Steps {
			if step.NodeID == previousPause {
				sess.PausedNodeID = previousPause
				sess.Cursor = step.Index
				sess.Status = StatusPaused
				break
			}
		}
	}
	return sess, trace, nil
}

// Cancel marks the task canceled; its id can never be used again.
func (m *Manager) Cancel(id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, seen := m.versionOf[id]; !seen {
		return ErrNotFound
	}
	m.canceled[id] = true
	if sess, ok := m.sessions[id]; ok {
		sess.Status = StatusCanceled
		sess.PausedNodeID = ""
	}
	delete(m.sessions, id)
	return nil
}

// SetBreakpoint updates a node breakpoint while preserving the task.
func (m *Manager) SetBreakpoint(id int64, nodeID string, enabled bool) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, err := m.getLocked(id)
	if err != nil {
		return nil, err
	}
	if _, ok := m.graph.Node(nodeID); !ok {
		return nil, fmt.Errorf("节点 %s 不存在", nodeID)
	}
	if enabled {
		sess.Breakpoints[nodeID] = true
	} else {
		delete(sess.Breakpoints, nodeID)
	}
	return sess, nil
}

// Resume moves the cursor forward until the next breakpoint or the end.
func (m *Manager) Resume(id int64) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, err := m.getLocked(id)
	if err != nil {
		return nil, err
	}
	for sess.Cursor < len(sess.Trace.Steps)-1 {
		sess.Cursor++
		nodeID := sess.Trace.Steps[sess.Cursor].NodeID
		if sess.Breakpoints[nodeID] {
			sess.PausedNodeID = nodeID
			sess.Status = StatusPaused
			return sess, nil
		}
	}
	sess.PausedNodeID = ""
	sess.Status = StatusFinished
	return sess, nil
}
