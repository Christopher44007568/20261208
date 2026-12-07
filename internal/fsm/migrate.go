package fsm

import "fmt"

// CurrentSchemaVersion is bumped whenever the Project shape changes.
const CurrentSchemaVersion = 2

// LegacyProject mirrors the v1 payload shape. Legacy machines used
// "nodes"/"links", an "entry" state, on-link "when" guards and "effects"
// (action ids that were not always declared in the action catalogue).
type LegacyProject struct {
	SchemaVersion int    `json:"schemaVersion"`
	Name          string `json:"name"`
	Entry         string `json:"entry"`
	Nodes         []struct {
		ID    string  `json:"id"`
		Title string  `json:"title"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
		End   bool    `json:"end"`
	} `json:"nodes"`
	Links []struct {
		ID       string   `json:"id"`
		From     string   `json:"from"`
		To       string   `json:"to"`
		On       string   `json:"on"`
		When     string   `json:"when"`
		Rank     int      `json:"rank"`
		Effects  []string `json:"effects"`
		Fallback bool     `json:"fallback"`
	} `json:"links"`
	Effects []struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Type   string `json:"type"`
		Var    string `json:"var"`
		Value  string `json:"value"`
		Signal string `json:"signal"`
	} `json:"effects"`
	Vars []struct {
		ID   string      `json:"id"`
		Kind string      `json:"kind"`
		Init interface{} `json:"init"`
	} `json:"vars"`
}

// ImportResult is returned by the import endpoint. UnmappedActions lists
// legacy action ids that have no definition and therefore must be mapped in
// the pending mapping area before publishing.
type ImportResult struct {
	Project         Project    `json:"project"`
	MigratedFrom    int        `json:"migratedFrom"`
	UnmappedActions []Unmapped `json:"unmappedActions"`
	Warnings        []string   `json:"warnings"`
	ChangedKeys     []string   `json:"changedKeys"`
}

// Unmapped is one entry in the pending mapping area.
type Unmapped struct {
	LegacyID    string   `json:"legacyId"`
	UsedBy      []string `json:"usedBy"`
	Suggestions []string `json:"suggestions"`
	ResolvedTo  string   `json:"resolvedTo,omitempty"`
}

// MigrateLegacy converts a v1 payload into the current Project shape and
// records every referenced but undeclared action as an unmapped entry.
func MigrateLegacy(legacy *LegacyProject) ImportResult {
	p := Project{
		SchemaVersion: CurrentSchemaVersion,
		ID:            "imported-" + safeName(legacy.Name),
		Name:          legacy.Name,
		InitialState:  legacy.Entry,
		States:        make([]State, 0, len(legacy.Nodes)),
		Transitions:   make([]Transition, 0, len(legacy.Links)),
		Actions:       make([]ActionDef, 0, len(legacy.Effects)),
		Variables:     make([]VariableDef, 0, len(legacy.Vars)),
		Scenarios:     []Scenario{},
	}
	warnings := []string{}

	for _, n := range legacy.Nodes {
		p.States = append(p.States, State{
			ID: n.ID, Label: orDefault(n.Title, n.ID), X: n.X, Y: n.Y, Final: n.End,
		})
	}

	definedActions := map[string]bool{}
	for _, e := range legacy.Effects {
		definedActions[e.ID] = true
		kind := e.Type
		if kind != "assign" && kind != "emit" {
			kind = "assign"
			warnings = append(warnings, fmt.Sprintf("effect %q had unknown type %q, defaulted to assign", e.ID, e.Type))
		}
		p.Actions = append(p.Actions, ActionDef{
			ID: e.ID, Label: orDefault(e.Title, e.ID), Kind: kind,
			Target: e.Var, Expr: e.Value, Event: e.Signal,
		})
	}

	referenced := map[string][]string{}
	for _, l := range legacy.Links {
		t := Transition{
			ID:     orDefault(l.ID, "tr-"+l.From+"-"+l.To),
			Source: l.From, Target: l.To, Event: l.On, Guard: l.When,
			Priority: l.Rank, IsDefault: l.Fallback, Actions: append([]string{}, l.Effects...),
		}
		p.Transitions = append(p.Transitions, t)
		for _, effectID := range l.Effects {
			if !definedActions[effectID] {
				referenced[effectID] = append(referenced[effectID], t.ID)
			}
		}
	}

	unmapped := make([]Unmapped, 0, len(referenced))
	for id, usedBy := range referenced {
		unmapped = append(unmapped, Unmapped{
			LegacyID:    id,
			UsedBy:      usedBy,
			Suggestions: actionSuggestions(p.Actions, id),
		})
		warnings = append(warnings, fmt.Sprintf("legacy action %q is unknown and awaits mapping", id))
	}

	for _, v := range legacy.Vars {
		kind := v.Kind
		if kind != "number" && kind != "string" && kind != "bool" {
			kind = "number"
		}
		p.Variables = append(p.Variables, VariableDef{ID: v.ID, Type: kind, Value: v.Init})
	}

	return ImportResult{
		Project:         p,
		MigratedFrom:    orVersion(legacy.SchemaVersion, 1),
		UnmappedActions: unmapped,
		Warnings:        warnings,
		ChangedKeys:     []string{"states", "transitions", "actions", "variables", "initialState"},
	}
}

// ApplyActionMapping resolves an unmapped legacy action to an existing
// action definition (or removes the reference when target is empty).
func ApplyActionMapping(p *Project, unmapped []Unmapped, legacyID, target string) []Unmapped {
	for i := range p.Transitions {
		kept := p.Transitions[i].Actions[:0]
		for _, id := range p.Transitions[i].Actions {
			if id != legacyID {
				kept = append(kept, id)
				continue
			}
			if target != "" {
				kept = append(kept, target)
			}
		}
		p.Transitions[i].Actions = kept
	}
	for i := range unmapped {
		if unmapped[i].LegacyID == legacyID {
			unmapped[i].ResolvedTo = target
		}
	}
	return unmapped
}

func actionSuggestions(actions []ActionDef, legacyID string) []string {
	out := make([]string, 0, len(actions))
	for _, a := range actions {
		out = append(out, a.ID)
	}
	return out
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func orVersion(v, fallback int) int {
	if v == 0 {
		return fallback
	}
	return v
}

func safeName(name string) string {
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == ' ' || c == '/' || c == '\\' {
			c = '-'
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return "machine"
	}
	return string(out)
}
