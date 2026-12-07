package fsm

import "testing"

func legacyFixture() *LegacyProject {
	legacy := &LegacyProject{
		SchemaVersion: 1,
		Name:          "Legacy Flow",
		Entry:         "start",
	}
	legacy.Nodes = append(legacy.Nodes,
		struct {
			ID    string  `json:"id"`
			Title string  `json:"title"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
			End   bool    `json:"end"`
		}{ID: "start", Title: "Start", X: 10, Y: 10},
		struct {
			ID    string  `json:"id"`
			Title string  `json:"title"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
			End   bool    `json:"end"`
		}{ID: "end", Title: "End", X: 200, Y: 10, End: true},
	)
	legacy.Links = append(legacy.Links,
		struct {
			ID       string   `json:"id"`
			From     string   `json:"from"`
			To       string   `json:"to"`
			On       string   `json:"on"`
			When     string   `json:"when"`
			Rank     int      `json:"rank"`
			Effects  []string `json:"effects"`
			Fallback bool     `json:"fallback"`
		}{ID: "l1", From: "start", To: "end", On: "go", Rank: 1, Effects: []string{"known", "mystery"}},
	)
	legacy.Effects = append(legacy.Effects,
		struct {
			ID     string `json:"id"`
			Title  string `json:"title"`
			Type   string `json:"type"`
			Var    string `json:"var"`
			Value  string `json:"value"`
			Signal string `json:"signal"`
		}{ID: "known", Title: "Known", Type: "assign", Var: "n", Value: "n + 1"},
	)
	legacy.Vars = append(legacy.Vars,
		struct {
			ID   string      `json:"id"`
			Kind string      `json:"kind"`
			Init interface{} `json:"init"`
		}{ID: "n", Kind: "number", Init: float64(0)},
	)
	return legacy
}

func TestMigrateLegacyUnknownActionPending(t *testing.T) {
	result := MigrateLegacy(legacyFixture())
	if result.MigratedFrom != 1 || result.Project.SchemaVersion != CurrentSchemaVersion {
		t.Fatalf("migration version wrong: %+v", result)
	}
	if len(result.UnmappedActions) != 1 || result.UnmappedActions[0].LegacyID != "mystery" {
		t.Fatalf("expected mystery in pending area, got %+v", result.UnmappedActions)
	}
	if result.Project.InitialState != "start" || len(result.Project.States) != 2 {
		t.Fatalf("states/entry migration failed: %+v", result.Project)
	}

	// Before mapping, publish must fail on the unknown action.
	if !Validate(&result.Project).HasErrors() {
		t.Fatal("unmapped action should block publishing")
	}

	unmapped := ApplyActionMapping(&result.Project, result.UnmappedActions, "mystery", "known")
	if unmapped[0].ResolvedTo != "known" {
		t.Fatalf("mapping not recorded: %+v", unmapped)
	}
	tr := result.Project.Transitions[0]
	if len(tr.Actions) != 2 || tr.Actions[1] != "known" {
		t.Fatalf("expected action rewritten to known, got %v", tr.Actions)
	}
	if Validate(&result.Project).HasErrors() {
		t.Fatal("project should publish after mapping the unknown action")
	}
}

func TestApplyMappingRemoveReference(t *testing.T) {
	result := MigrateLegacy(legacyFixture())
	ApplyActionMapping(&result.Project, result.UnmappedActions, "mystery", "")
	if got := result.Project.Transitions[0].Actions; len(got) != 1 || got[0] != "known" {
		t.Fatalf("expected mystery reference removed, got %v", got)
	}
}

func TestIncrementalRecompute(t *testing.T) {
	p := sampleProject()
	analyzer := NewAnalyzer(p)
	first := analyzer.Analyze(p, nil)
	if !first.Publishable {
		t.Fatalf("unexpected first analysis: %+v", first)
	}

	// Identical input: nothing recomputed.
	same := analyzer.Analyze(p, nil)
	if len(same.ChangedKeys) != 0 {
		t.Fatalf("unchanged project should report no changed keys, got %v", same.ChangedKeys)
	}

	// Only a variable changes: states/transitions regions stay untouched and
	// cached reachability must be reused.
	modified := cloneProject(p)
	modified.Variables[0].Value = float64(99)
	analysis := analyzer.Analyze(modified, nil)
	if !contains(analysis.ChangedKeys, "variables") {
		t.Fatalf("variables change not detected: %v", analysis.ChangedKeys)
	}
	if contains(analysis.ChangedKeys, "states") || contains(analysis.ChangedKeys, "transitions") {
		t.Fatalf("unaffected regions must not recompute: %v", analysis.ChangedKeys)
	}
	if len(analysis.Reachability.Unreachable) != 0 {
		t.Fatal("cached reachability should still mark every state reachable")
	}
}

func TestReplayOnlyTouchedRegions(t *testing.T) {
	p := sampleProject()
	analyzer := NewAnalyzer(p)
	ops := []Op{
		{Type: "upsertVariable", Path: "variables", Data: VariableDef{ID: "tries", Type: "number", Value: float64(5)}},
	}
	result, err := analyzer.Replay(p, ops)
	if err != nil {
		t.Fatal(err)
	}
	if result.AppliedOps != 1 || !contains(result.ChangedKeys, "variables") {
		t.Fatalf("replay change set wrong: %+v", result)
	}
	if !contains(result.SkippedKeys, "transitions") || !contains(result.SkippedKeys, "states") {
		t.Fatalf("untouched regions should be skipped: %v", result.SkippedKeys)
	}
	if result.Project.Variables[0].Value != float64(5) {
		t.Fatalf("replay did not apply op: %+v", result.Project.Variables)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
