package session

import "ruledebugger/internal/engine"

// Status values for a debug task.
const (
	StatusRunning  = "running"
	StatusPaused   = "paused"
	StatusFinished = "finished"
	StatusCanceled = "canceled"
)

// Session is one visual rule-debug task bound to a specific graph version.
type Session struct {
	ID           int64           `json:"id"`
	GraphID      string          `json:"graphId"`
	GraphVersion int             `json:"graphVersion"`
	Status       string          `json:"status"`
	Variables    map[string]any  `json:"variables"`
	Breakpoints  map[string]bool `json:"breakpoints"`
	PausedNodeID string          `json:"pausedNodeId"`
	Cursor       int             `json:"cursor"`
	Trace        *engine.Trace   `json:"-"`
	ReplayCount  int             `json:"replayCount"`
}

// cloneVars returns a deep-enough copy of the JSON-style variable map so
// replay editing never touches the original rule data or caller input.
func cloneVars(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneBreakpoints(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (s *Session) SnapshotVariables() map[string]any {
	return cloneVars(s.Variables)
}

func (s *Session) SnapshotBreakpoints() map[string]bool {
	return cloneBreakpoints(s.Breakpoints)
}

// applyInitialPause pauses at the first trace node that has a breakpoint.
// When no breakpoint matches, the task stays at the start node and keeps
// all breakpoints for later replay.
func (s *Session) applyInitialPause() {
	if s.Trace == nil {
		return
	}
	for _, step := range s.Trace.Steps {
		if s.Breakpoints[step.NodeID] {
			s.Cursor = step.Index
			s.PausedNodeID = step.NodeID
			s.Status = StatusPaused
			return
		}
	}
	s.Cursor = 0
	s.PausedNodeID = ""
}
