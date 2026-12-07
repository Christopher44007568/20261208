package fsm

import (
	"encoding/json"
	"fmt"
)

func applyOp(p *Project, op Op) error {
	switch op.Type {
	case "upsertState":
		var s State
		if err := decode(op.Data, &s); err != nil {
			return err
		}
		upsertState(p, s)
	case "deleteState":
		id, err := asString(op.Data)
		if err != nil {
			return err
		}
		deleteState(p, id)
	case "upsertTransition":
		var t Transition
		if err := decode(op.Data, &t); err != nil {
			return err
		}
		upsertTransition(p, t)
	case "deleteTransition":
		id, err := asString(op.Data)
		if err != nil {
			return err
		}
		deleteTransition(p, id)
	case "upsertAction":
		var a ActionDef
		if err := decode(op.Data, &a); err != nil {
			return err
		}
		upsertAction(p, a)
	case "deleteAction":
		id, err := asString(op.Data)
		if err != nil {
			return err
		}
		deleteAction(p, id)
	case "upsertVariable":
		var v VariableDef
		if err := decode(op.Data, &v); err != nil {
			return err
		}
		upsertVariable(p, v)
	case "setInitialState":
		id, err := asString(op.Data)
		if err != nil {
			return err
		}
		p.InitialState = id
	case "upsertScenario":
		var s Scenario
		if err := decode(op.Data, &s); err != nil {
			return err
		}
		upsertScenario(p, s)
	default:
		return fmt.Errorf("unknown op type %q", op.Type)
	}
	return nil
}

func decode(data interface{}, target interface{}) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, target)
}

func asString(data interface{}) (string, error) {
	s, ok := data.(string)
	if !ok {
		return "", fmt.Errorf("expected string payload, got %T", data)
	}
	return s, nil
}

func upsertState(p *Project, s State) {
	for i, existing := range p.States {
		if existing.ID == s.ID {
			p.States[i] = s
			return
		}
	}
	p.States = append(p.States, s)
}

func deleteState(p *Project, id string) {
	states := p.States[:0]
	for _, s := range p.States {
		if s.ID != id {
			states = append(states, s)
		}
	}
	p.States = states
	transitions := p.Transitions[:0]
	for _, t := range p.Transitions {
		if t.Source != id && t.Target != id {
			transitions = append(transitions, t)
		}
	}
	p.Transitions = transitions
}

func upsertTransition(p *Project, t Transition) {
	for i, existing := range p.Transitions {
		if existing.ID == t.ID {
			p.Transitions[i] = t
			return
		}
	}
	p.Transitions = append(p.Transitions, t)
}

func deleteTransition(p *Project, id string) {
	transitions := p.Transitions[:0]
	for _, t := range p.Transitions {
		if t.ID != id {
			transitions = append(transitions, t)
		}
	}
	p.Transitions = transitions
}

func upsertAction(p *Project, a ActionDef) {
	for i, existing := range p.Actions {
		if existing.ID == a.ID {
			p.Actions[i] = a
			return
		}
	}
	p.Actions = append(p.Actions, a)
}

func deleteAction(p *Project, id string) {
	actions := p.Actions[:0]
	for _, a := range p.Actions {
		if a.ID != id {
			actions = append(actions, a)
		}
	}
	p.Actions = actions
	for i := range p.Transitions {
		kept := p.Transitions[i].Actions[:0]
		for _, actionID := range p.Transitions[i].Actions {
			if actionID != id {
				kept = append(kept, actionID)
			}
		}
		p.Transitions[i].Actions = kept
	}
}

func upsertVariable(p *Project, v VariableDef) {
	for i, existing := range p.Variables {
		if existing.ID == v.ID {
			p.Variables[i] = v
			return
		}
	}
	p.Variables = append(p.Variables, v)
}

func upsertScenario(p *Project, s Scenario) {
	for i, existing := range p.Scenarios {
		if existing.ID == s.ID {
			p.Scenarios[i] = s
			return
		}
	}
	p.Scenarios = append(p.Scenarios, s)
}
