package fsm

import "fmt"

// Validate runs the full publish-time check. Any error-severity issue makes
// the project unpublishable; warnings are reported but never block.
func Validate(p *Project) Issues {
	issues := Issues{}
	stateSet := map[string]bool{}

	for _, s := range p.States {
		if s.ID == "" {
			issues = append(issues, Issue{"STATE_EMPTY_ID", "error", s.ID, "state has an empty id"})
			continue
		}
		if stateSet[s.ID] {
			issues = append(issues, Issue{"STATE_DUPLICATE", "error", s.ID,
				fmt.Sprintf("duplicate state id %q", s.ID)})
		}
		stateSet[s.ID] = true
	}

	if p.InitialState == "" {
		issues = append(issues, Issue{"INITIAL_MISSING", "error", "", "no initial state declared"})
	} else if !stateSet[p.InitialState] {
		issues = append(issues, Issue{"INITIAL_UNKNOWN", "error", p.InitialState,
			fmt.Sprintf("initial state %q does not exist", p.InitialState)})
	}

	actionSet := map[string]bool{}
	for _, a := range p.Actions {
		if a.ID == "" {
			issues = append(issues, Issue{"ACTION_EMPTY_ID", "error", "", "action has an empty id"})
			continue
		}
		if actionSet[a.ID] {
			issues = append(issues, Issue{"ACTION_DUPLICATE", "error", a.ID,
				fmt.Sprintf("duplicate action id %q", a.ID)})
		}
		actionSet[a.ID] = true
		if a.Kind == "assign" {
			if a.Target == "" {
				issues = append(issues, Issue{"ACTION_NO_TARGET", "error", a.ID,
					"assign action needs a target variable"})
			}
			if err := CheckSyntax(a.Expr); err != nil {
				issues = append(issues, Issue{"ACTION_BAD_EXPR", "error", a.ID,
					fmt.Sprintf("action expression invalid: %v", err)})
			}
		} else if a.Kind != "emit" {
			issues = append(issues, Issue{"ACTION_BAD_KIND", "error", a.ID,
				fmt.Sprintf("unknown action kind %q", a.Kind)})
		}
	}

	transitionIDs := map[string]bool{}
	prioritySeen := map[string]bool{}
	for _, t := range p.Transitions {
		if t.ID == "" {
			issues = append(issues, Issue{"TRANSITION_EMPTY_ID", "error", "", "transition has an empty id"})
			continue
		}
		if transitionIDs[t.ID] {
			issues = append(issues, Issue{"TRANSITION_DUPLICATE", "error", t.ID,
				fmt.Sprintf("duplicate transition id %q", t.ID)})
		}
		transitionIDs[t.ID] = true

		if !stateSet[t.Source] {
			issues = append(issues, Issue{"TRANSITION_BAD_SOURCE", "error", t.ID,
				fmt.Sprintf("source state %q does not exist", t.Source)})
		}
		if !stateSet[t.Target] {
			issues = append(issues, Issue{"TRANSITION_BAD_TARGET", "error", t.ID,
				fmt.Sprintf("target state %q does not exist", t.Target)})
		}

		bucket := priorityBucket(t)
		key := fmt.Sprintf("%s|%s|%d", t.Source, bucket, t.Priority)
		if prioritySeen[key] {
			issues = append(issues, Issue{"PRIORITY_DUPLICATE", "error", t.ID,
				fmt.Sprintf("duplicate priority %d for %s transitions out of state %q",
					t.Priority, bucketLabel(t), t.Source)})
		}
		prioritySeen[key] = true

		if err := CheckSyntax(t.Guard); err != nil {
			issues = append(issues, Issue{"GUARD_BAD_SYNTAX", "error", t.ID,
				fmt.Sprintf("guard syntax invalid: %v", err)})
		}
		for _, actionID := range t.Actions {
			if !actionSet[actionID] {
				issues = append(issues, Issue{"TRANSITION_UNKNOWN_ACTION", "error", t.ID,
					fmt.Sprintf("transition references unknown action %q", actionID)})
			}
		}
	}

	reach := ComputeReachability(p)
	for _, id := range reach.Unreachable {
		issues = append(issues, Issue{"STATE_UNREACHABLE", "error", id,
			fmt.Sprintf("state %q is unreachable from the initial state", id)})
	}
	return issues
}

func priorityBucket(t Transition) string {
	if t.IsDefault || t.Event == "" {
		return "__default__"
	}
	return t.Event
}

func bucketLabel(t Transition) string {
	if t.IsDefault || t.Event == "" {
		return "default"
	}
	return fmt.Sprintf("event %q", t.Event)
}

// ComputeReachability performs a BFS over transition edges starting at the
// initial state, ignoring guards (a state guarded false still counts as
// structurally reachable).
func ComputeReachability(p *Project) Reachability {
	reachable := map[string]bool{}
	if p.InitialState == "" {
		return Reachability{Reachable: reachable, Unreachable: []string{}}
	}
	queue := []string{p.InitialState}
	reachable[p.InitialState] = true
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, t := range p.Transitions {
			if t.Source != cur || reachable[t.Target] {
				continue
			}
			reachable[t.Target] = true
			queue = append(queue, t.Target)
		}
	}
	unreachable := make([]string, 0)
	for _, s := range p.States {
		if !reachable[s.ID] {
			unreachable = append(unreachable, s.ID)
		}
	}
	return Reachability{Reachable: reachable, Unreachable: unreachable}
}
