package fsm

import (
	"fmt"
	"sort"
)

const maxSteps = 10000

// Simulate replays a scenario (variable overrides + an event stream) and
// returns the full hit path: every state visited, every guard considered,
// every action executed and the variables after each step.
func Simulate(p *Project, sc *Scenario) *Trace {
	trace := &Trace{
		Steps:         []Step{},
		EmittedEvents: []string{},
		Errors:        []string{},
		Variables:     map[string]interface{}{},
	}

	stateIndex := indexStates(p.States)
	if _, ok := stateIndex[p.InitialState]; !ok {
		trace.Errors = append(trace.Errors, fmt.Sprintf("initial state %q does not exist", p.InitialState))
		trace.StoppedReason = "invalid-initial-state"
		return trace
	}

	vars := initialVariables(p.Variables)
	for k, v := range sc.Variables {
		vars[k] = v
	}
	for k, v := range vars {
		trace.Variables[k] = v
	}

	actionIndex := indexActions(p.Actions)
	trace.StartState = p.InitialState
	current := p.InitialState

	// Step 0: the initial state before any event is consumed.
	trace.Steps = append(trace.Steps, Step{
		Index:     0,
		StateID:   current,
		Note:      "initial",
		Actions:   []ActionRun{},
		GuardHits: []GuardEval{},
		VarsAfter: cloneVars(vars),
	})

	for _, event := range sc.Events {
		if len(trace.Steps) > maxSteps {
			trace.Errors = append(trace.Errors, "simulation aborted: step limit exceeded")
			trace.StoppedReason = "step-limit"
			break
		}
		step, moved := fireTransition(p, stateIndex, actionIndex, current, event, vars, trace)
		trace.Steps = append(trace.Steps, step)
		if !moved {
			trace.StoppedReason = "no-transition"
			break
		}
		current = step.StateID
		if state, ok := stateIndex[current]; ok && state.Final {
			trace.StoppedReason = "final-state"
			break
		}
	}

	if trace.StoppedReason == "" {
		trace.StoppedReason = "events-consumed"
	}
	trace.EndState = current
	trace.Variables = cloneVars(vars)
	trace.OK = len(trace.Errors) == 0
	return trace
}

func fireTransition(p *Project, states map[string]State, actions map[string]ActionDef,
	current, event string, vars map[string]interface{}, trace *Trace) (Step, bool) {

	candidates := candidatesFor(p.Transitions, current, event)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Priority != candidates[j].Priority {
			return candidates[i].Priority > candidates[j].Priority
		}
		return candidates[i].ID < candidates[j].ID
	})

	step := Step{
		Index:     len(trace.Steps),
		StateID:   current,
		Event:     event,
		Actions:   []ActionRun{},
		GuardHits: []GuardEval{},
		VarsAfter: cloneVars(vars),
	}

	for _, cand := range candidates {
		result, err := EvalBool(cand.Guard, vars)
		ge := GuardEval{
			TransitionID: cand.ID,
			Guard:        cand.Guard,
			Priority:     cand.Priority,
			Result:       result,
		}
		if err != nil {
			ge.Error = err.Error()
			trace.Errors = append(trace.Errors,
				fmt.Sprintf("guard error in transition %s: %v", cand.ID, err))
		}
		step.GuardHits = append(step.GuardHits, ge)
		if err != nil || !result {
			continue
		}

		// Winning transition: run its actions, then move to the target.
		step.TransitionID = cand.ID
		step.IsDefault = cand.IsDefault || cand.Event == ""
		for _, actionID := range cand.Actions {
			run := executeAction(actionID, actions, vars, trace)
			step.Actions = append(step.Actions, run)
		}
		if _, ok := states[cand.Target]; !ok {
			trace.Errors = append(trace.Errors,
				fmt.Sprintf("transition %s targets missing state %q", cand.ID, cand.Target))
			step.Note = "missing-target"
			step.VarsAfter = cloneVars(vars)
			return step, false
		}
		step.StateID = cand.Target
		step.VarsAfter = cloneVars(vars)
		return step, true
	}

	step.Note = "no-transition"
	return step, false
}

func candidatesFor(all []Transition, source, event string) []Transition {
	out := make([]Transition, 0)
	for _, t := range all {
		if t.Source != source {
			continue
		}
		if t.IsDefault || t.Event == "" || t.Event == event {
			out = append(out, t)
		}
	}
	return out
}

func executeAction(actionID string, actions map[string]ActionDef,
	vars map[string]interface{}, trace *Trace) ActionRun {
	run := ActionRun{ActionID: actionID}
	def, ok := actions[actionID]
	if !ok {
		run.Error = fmt.Sprintf("unknown action %q", actionID)
		trace.Errors = append(trace.Errors, run.Error)
		return run
	}
	run.Kind = def.Kind
	switch def.Kind {
	case "assign":
		val, err := EvalExpression(def.Expr, vars)
		if err != nil {
			run.Error = err.Error()
			trace.Errors = append(trace.Errors,
				fmt.Sprintf("action %s: %v", def.ID, err))
			run.Detail = fmt.Sprintf("%s = <error>", def.Target)
			return run
		}
		vars[def.Target] = val
		run.Detail = fmt.Sprintf("%s = %v", def.Target, val)
	case "emit":
		trace.EmittedEvents = append(trace.EmittedEvents, def.Event)
		run.Detail = fmt.Sprintf("emit %s", def.Event)
	default:
		run.Error = fmt.Sprintf("unknown action kind %q", def.Kind)
		trace.Errors = append(trace.Errors, run.Error)
	}
	return run
}

func indexStates(states []State) map[string]State {
	m := make(map[string]State, len(states))
	for _, s := range states {
		m[s.ID] = s
	}
	return m
}

func indexActions(actions []ActionDef) map[string]ActionDef {
	m := make(map[string]ActionDef, len(actions))
	for _, a := range actions {
		m[a.ID] = a
	}
	return m
}

func initialVariables(defs []VariableDef) map[string]interface{} {
	vars := make(map[string]interface{}, len(defs))
	for _, d := range defs {
		vars[d.ID] = d.Value
	}
	return vars
}

func cloneVars(in map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
