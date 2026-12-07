package fsm

// Project is the on-the-wire and on-disk representation of an editable
// state machine. The SchemaVersion field allows older payloads to be
// migrated into the current structure.
type Project struct {
	SchemaVersion int           `json:"schemaVersion"`
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	InitialState  string        `json:"initialState"`
	States        []State       `json:"states"`
	Transitions   []Transition  `json:"transitions"`
	Actions       []ActionDef   `json:"actions"`
	Variables     []VariableDef `json:"variables"`
	Scenarios     []Scenario    `json:"scenarios"`
}

type State struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Final bool    `json:"final"`
}

// Transition fires on Event from Source when Guard evaluates to true.
// An empty Event marks the transition as a default (catch-all) transition.
// Priority disambiguates candidates sharing the same source and event;
// duplicates are rejected at publish time.
type Transition struct {
	ID        string   `json:"id"`
	Source    string   `json:"source"`
	Target    string   `json:"target"`
	Event     string   `json:"event"`
	Guard     string   `json:"guard"`
	Priority  int      `json:"priority"`
	Actions   []string `json:"actions"`
	IsDefault bool     `json:"isDefault"`
}

type ActionDef struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Kind   string `json:"kind"` // "assign" or "emit"
	Target string `json:"target,omitempty"`
	Expr   string `json:"expr,omitempty"`
	Event  string `json:"event,omitempty"`
}

type VariableDef struct {
	ID    string      `json:"id"`
	Type  string      `json:"type"` // "number" | "string" | "bool"
	Value interface{} `json:"value"`
}

type Scenario struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Variables map[string]interface{} `json:"variables"`
	Events    []string               `json:"events"`
}

// Step is one visited node on the full hit path.
type Step struct {
	Index        int                    `json:"index"`
	StateID      string                 `json:"stateId"`
	Event        string                 `json:"event,omitempty"`
	TransitionID string                 `json:"transitionId,omitempty"`
	IsDefault    bool                   `json:"isDefault"`
	Guard        string                 `json:"guard,omitempty"`
	GuardHits    []GuardEval            `json:"guardHits,omitempty"`
	Actions      []ActionRun            `json:"actions"`
	VarsAfter    map[string]interface{} `json:"varsAfter"`
	Note         string                 `json:"note,omitempty"`
}

type GuardEval struct {
	TransitionID string `json:"transitionId"`
	Guard        string `json:"guard"`
	Priority     int    `json:"priority"`
	Result       bool   `json:"result"`
	Error        string `json:"error,omitempty"`
}

type ActionRun struct {
	ActionID string `json:"actionId"`
	Kind     string `json:"kind"`
	Detail   string `json:"detail"`
	Error    string `json:"error,omitempty"`
}

// Trace is the complete simulation outcome, including the full hit path.
type Trace struct {
	OK            bool                   `json:"ok"`
	StartState    string                 `json:"startState"`
	EndState      string                 `json:"endState"`
	Variables     map[string]interface{} `json:"variables"`
	Steps         []Step                 `json:"steps"`
	EmittedEvents []string               `json:"emittedEvents"`
	Errors        []string               `json:"errors"`
	StoppedReason string                 `json:"stoppedReason,omitempty"`
}

// Issue is a single validation finding. Severity "error" blocks publishing.
type Issue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Subject  string `json:"subject"` // state or transition id
	Message  string `json:"message"`
}

// Reachability records which states are reachable from the initial state.
type Reachability struct {
	Reachable   map[string]bool `json:"reachable"`
	Unreachable []string        `json:"unreachable"`
}

type Analysis struct {
	Issues       Issues       `json:"issues"`
	Reachability Reachability `json:"reachability"`
	Publishable  bool         `json:"publishable"`
	RecomputedAt string       `json:"recomputedAt"`
	ChangedKeys  []string     `json:"changedKeys"`
}

type Issues []Issue

func (i Issues) HasErrors() bool {
	for _, issue := range i {
		if issue.Severity == "error" {
			return true
		}
	}
	return false
}
