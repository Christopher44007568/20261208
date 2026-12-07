package fsm

import "testing"

func TestEvalExpression(t *testing.T) {
	vars := map[string]interface{}{
		"count": float64(3),
		"name":  "cart",
		"flag":  true,
	}
	cases := []struct {
		src string
		out interface{}
	}{
		{"1 + 2 * 3", float64(7)},
		{"(1 + 2) * 3", float64(9)},
		{"count > 2 && flag", true},
		{"count == 3 || flag == false", true},
		{`name == "cart"`, true},
		{`"a" + "b"`, "ab"},
		{"!(count < 1)", true},
		{"count != 4", true},
	}
	for _, tc := range cases {
		got, err := EvalExpression(tc.src, vars)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", tc.src, err)
		}
		if got != tc.out {
			t.Fatalf("%s = %v (%T), want %v (%T)", tc.src, got, got, tc.out, tc.out)
		}
	}

	if _, err := EvalExpression("count +", vars); err == nil {
		t.Fatal("expected syntax error for truncated expression")
	}
	if _, err := EvalBool("count", vars); err == nil {
		t.Fatal("expected type error: non-bool guard")
	}
	if ok, err := EvalBool("  ", vars); err != nil || !ok {
		t.Fatal("empty guard should evaluate to true")
	}
	if _, err := EvalExpression("missingVar", vars); err == nil {
		t.Fatal("expected unknown variable error")
	}
}

func sampleProject() *Project {
	return &Project{
		SchemaVersion: CurrentSchemaVersion,
		ID:            "demo",
		Name:          "Demo",
		InitialState:  "idle",
		States: []State{
			{ID: "idle", Label: "Idle", X: 80, Y: 80},
			{ID: "checking", Label: "Checking", X: 300, Y: 80},
			{ID: "done", Label: "Done", X: 520, Y: 80, Final: true},
		},
		Actions: []ActionDef{
			{ID: "inc", Label: "Inc", Kind: "assign", Target: "tries", Expr: "tries + 1"},
			{ID: "ping", Label: "Ping", Kind: "emit", Event: "checked"},
		},
		Variables: []VariableDef{
			{ID: "tries", Type: "number", Value: float64(0)},
			{ID: "ok", Type: "bool", Value: false},
		},
		Transitions: []Transition{
			{ID: "t1", Source: "idle", Target: "checking", Event: "submit", Priority: 10, Actions: []string{"inc"}},
			{ID: "t2", Source: "checking", Target: "done", Event: "result", Guard: "ok == true", Priority: 10},
			{ID: "t3", Source: "checking", Target: "idle", Event: "result", Guard: "ok == false", Priority: 5, Actions: []string{"ping"}},
			{ID: "t4", Source: "checking", Target: "idle", IsDefault: true, Priority: 1},
		},
	}
}

func TestSimulateFullPath(t *testing.T) {
	p := sampleProject()
	sc := &Scenario{
		ID:        "s1",
		Name:      "retry then succeed",
		Variables: map[string]interface{}{"tries": float64(0), "ok": false},
		Events:    []string{"submit", "result", "submit", "result"},
	}
	trace := Simulate(p, sc)
	if !trace.OK {
		t.Fatalf("simulation errors: %v", trace.Errors)
	}
	// initial + one step per consumed event = 5 path nodes
	if len(trace.Steps) != 5 {
		t.Fatalf("expected 5 steps, got %d: %+v", len(trace.Steps), trace.Steps)
	}
	wantPath := []string{"idle", "checking", "idle", "checking", "idle"}
	for i, want := range wantPath {
		if trace.Steps[i].StateID != want {
			t.Fatalf("step %d state = %q, want %q", i, trace.Steps[i].StateID, want)
		}
	}
	if trace.EndState != "idle" || trace.StoppedReason != "events-consumed" {
		t.Fatalf("unexpected retry-run end: %s / %s", trace.EndState, trace.StoppedReason)
	}
	if trace.Variables["tries"] != float64(2) {
		t.Fatalf("tries = %v, want 2", trace.Variables["tries"])
	}
	if len(trace.EmittedEvents) != 2 || trace.EmittedEvents[0] != "checked" {
		t.Fatalf("emitted events = %v", trace.EmittedEvents)
	}
	// Guard hits must record the rejected high-priority guard on each result.
	retry := trace.Steps[2]
	if len(retry.GuardHits) < 2 || retry.GuardHits[0].Result {
		t.Fatalf("expected first candidate guard to fail: %+v", retry.GuardHits)
	}
	if retry.TransitionID != "t3" {
		t.Fatalf("retry should take t3, got %s", retry.TransitionID)
	}

	// Flip the scenario variable and re-run: the success path reaches done.
	sc.Variables["ok"] = true
	okTrace := Simulate(p, sc)
	if okTrace.EndState != "done" || okTrace.StoppedReason != "final-state" {
		t.Fatalf("expected done via success guard, got %s (%s)", okTrace.EndState, okTrace.StoppedReason)
	}
	successStep := okTrace.Steps[2]
	if successStep.TransitionID != "t2" {
		t.Fatalf("expected t2 when ok is true, got %s", successStep.TransitionID)
	}
}

func TestDefaultTransitionFires(t *testing.T) {
	p := sampleProject()
	sc := &Scenario{
		Variables: map[string]interface{}{"tries": float64(0), "ok": false},
		Events:    []string{"submit", "unexpected"},
	}
	trace := Simulate(p, sc)
	last := trace.Steps[len(trace.Steps)-1]
	if !last.IsDefault || last.TransitionID != "t4" {
		t.Fatalf("expected default transition t4, got %+v", last)
	}
}

func TestDuplicatePriorityBlocksPublish(t *testing.T) {
	p := sampleProject()
	p.Transitions = append(p.Transitions, Transition{
		ID: "tDup", Source: "idle", Target: "done", Event: "submit", Priority: 10,
	})
	issues := Validate(p)
	found := false
	for _, issue := range issues {
		if issue.Code == "PRIORITY_DUPLICATE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected PRIORITY_DUPLICATE, got %+v", issues)
	}
	if !issues.HasErrors() {
		t.Fatal("duplicate priority must block publish")
	}
}

func TestUnreachableStateBlocksPublish(t *testing.T) {
	p := sampleProject()
	p.States = append(p.States, State{ID: "orphan", Label: "Orphan", X: 10, Y: 10})
	issues := Validate(p)
	codes := map[string]bool{}
	for _, issue := range issues {
		codes[issue.Code] = true
	}
	if !codes["STATE_UNREACHABLE"] {
		t.Fatalf("expected STATE_UNREACHABLE, got %+v", issues)
	}
}

func TestValidProjectPublishes(t *testing.T) {
	issues := Validate(sampleProject())
	if issues.HasErrors() {
		t.Fatalf("clean project should publish, got %+v", issues)
	}
}
