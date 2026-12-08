package dqrulebench

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreKeepsRulesAndSamplesSeparate(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateRule(Rule{ID: "r1", Name: "规则一", Enabled: true, Operator: OpEmpty, Field: "name"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddSample(Sample{ID: "s1", Object: DataObject{ID: "o1", Fields: map[string]any{"name": ""}}}); err != nil {
		t.Fatal(err)
	}
	rulesData, err := os.ReadFile(filepath.Join(dir, "rules.json"))
	if err != nil {
		t.Fatalf("rules.json missing: %v", err)
	}
	samplesData, err := os.ReadFile(filepath.Join(dir, "samples.json"))
	if err != nil {
		t.Fatalf("samples.json missing: %v", err)
	}
	if !contains(string(rulesData), "r1") || contains(string(rulesData), "s1") {
		t.Fatalf("rules.json has wrong content: %s", rulesData)
	}
	if !contains(string(samplesData), "s1") || contains(string(samplesData), "r1") {
		t.Fatalf("samples.json has wrong content: %s", samplesData)
	}
	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.GetRule("r1"); !ok {
		t.Fatal("rule not reloaded")
	}
	if _, ok := reopened.GetSample("s1"); !ok {
		t.Fatal("sample not reloaded")
	}
}

func TestImportDoesNotOverwriteExpectations(t *testing.T) {
	store, _ := OpenStore("")
	_, _ = store.CreateRule(Rule{ID: "r_name_empty", Enabled: true, Operator: OpEmpty, Field: "name"})
	_, _ = store.AddSample(Sample{ID: "s1", Object: DataObject{ID: "o1", Fields: map[string]any{"name": "  "}}})
	if err := store.SetExpected("s1", "r_name_empty", true); err != nil {
		t.Fatal(err)
	}
	res, err := store.ImportSamples([]Sample{{
		ID:       "s1",
		Object:   DataObject{ID: "o1", Fields: map[string]any{"name": "Alice"}},
		Expected: map[string]bool{"r_name_empty": false},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.PreservedRules) != 1 || res.PreservedRules[0] != "r_name_empty" || res.PreservedExpects != 1 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	got, _ := store.GetSample("s1")
	if !got.Expected["r_name_empty"] {
		t.Fatal("existing expectation was overwritten by import")
	}
	if err := store.SetExpected("s1", "r_name_empty", false); err != nil {
		t.Fatal(err)
	}
	got, _ = store.GetSample("s1")
	if got.Expected["r_name_empty"] {
		t.Fatal("explicit SetExpected did not update")
	}
}

func TestEvidenceRetainedAcrossRuleFix(t *testing.T) {
	store, _ := OpenStore("")
	bench := NewBench(store)
	v1 := Rule{ID: "r_phone_bad", Name: "phone", Enabled: true, Operator: OpRegexMismatch, Field: "phone",
		Params: map[string]any{"pattern": `^1[3-9]\d{9}`}}
	_, _ = store.CreateRule(v1)
	for _, sm := range []Sample{
		{ID: "e1", Object: DataObject{ID: "o1", Fields: map[string]any{"phone": "12345"}}},
		{ID: "e2", Object: DataObject{ID: "o2", Fields: map[string]any{"phone": "1380013800"}}},
		{ID: "e3", Object: DataObject{ID: "o3", Fields: map[string]any{"phone": "13800138000"}}},
	} {
		_, _ = store.AddSample(sm)
	}
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		t.Fatal(err)
	}
	before := bench.EvidenceLog("r_phone_bad")
	if len(before) != 2 {
		t.Fatalf("v1 evidence want 2, got %d", len(before))
	}
	fixed := v1
	fixed.Params = map[string]any{"pattern": `^1[3-9]\d{9}$`}
	updated, err := store.EditRule("r_phone_bad", fixed)
	if err != nil || updated.Version != 2 {
		t.Fatalf("edit should bump version to 2: %+v err=%v", updated, err)
	}
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		t.Fatal(err)
	}
	after := bench.EvidenceLog("r_phone_bad")
	if len(after) != 4 {
		t.Fatalf("evidence after fix want 4 (v1 kept + v2 appended), got %d", len(after))
	}
	v1Kept, v2Added := 0, 0
	for _, ev := range after {
		switch ev.RuleVersion {
		case 1:
			v1Kept++
			if p := ev.RuleSnapshot.Params["pattern"]; p != `^1[3-9]\d{9}` {
				t.Fatalf("v1 snapshot pattern mutated: %v", p)
			}
		case 2:
			v2Added++
		}
	}
	if v1Kept != 2 || v2Added != 2 {
		t.Fatalf("versioned evidence counts wrong: v1=%d v2=%d", v1Kept, v2Added)
	}
}

func TestDeletedObjectBlocksConfirmation(t *testing.T) {
	store, _ := OpenStore("")
	bench := NewBench(store)
	_, _ = store.CreateRule(Rule{ID: "r_empty", Enabled: true, Operator: OpEmpty, Field: "name"})
	_, _ = store.AddSample(Sample{ID: "s1", Object: DataObject{ID: "obj-1", Fields: map[string]any{}}})
	res, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pending) != 1 {
		t.Fatalf("want 1 pending item, got %d", len(res.Pending))
	}
	rvID := res.Pending[0].ID
	if !store.DeleteObject("obj-1") {
		t.Fatal("delete object failed")
	}
	if ids := bench.InvalidateObjects("obj-1"); len(ids) != 1 || ids[0] != rvID {
		t.Fatalf("invalidate ids wrong: %v", ids)
	}
	_, err = bench.ConfirmReview(rvID)
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != CodeSourceObjectDeleted || ae.HTTP != 409 {
		t.Fatalf("confirm after delete should be 409 source_object_deleted, got %v", err)
	}
	if completed := bench.CompletedReviews(); len(completed) != 0 {
		t.Fatalf("invalidated item entered completed list: %+v", completed)
	}
	if pending := bench.ListReviews(ReviewPending); len(pending) != 0 {
		t.Fatalf("pending queue should be empty after invalidation: %+v", pending)
	}
}

func TestCheckpointRestoreFencesRunIdentity(t *testing.T) {
	store, _ := OpenStore("")
	bench := NewBench(store)
	_, _ = store.CreateRule(Rule{ID: "r_eq", Enabled: true, Operator: OpEq, Field: "status", Params: map[string]any{"value": "blocked"}})
	_, _ = store.AddSample(Sample{ID: "s1", Object: DataObject{ID: "o1", Fields: map[string]any{"status": "active"}}})

	t1, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		t.Fatal(err)
	}
	oldID := t1.Run.ID
	cp := bench.CreateCheckpoint("cp-1")
	restore, err := bench.RestoreCheckpoint(cp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restore.Gen != 1 || len(restore.InvalidatedRuns) != 1 || restore.InvalidatedRuns[0] != oldID {
		t.Fatalf("restore result wrong: %+v", restore)
	}
	oldRun, _ := bench.GetRun(oldID)
	if oldRun.Status != RunStale {
		t.Fatalf("old run status = %s, want stale", oldRun.Status)
	}
	_, err = bench.Rehearse(RehearseRequest{RunID: oldID})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != CodeStaleTaskIdentity || ae.HTTP != 409 {
		t.Fatalf("reuse stale identity should 409 stale_task_identity, got %v", err)
	}
	t2, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if t2.Run.ID == oldID || t2.Run.Gen != 1 {
		t.Fatalf("new run should be fresh at gen 1: %+v", t2.Run)
	}
}

func TestDisableRuleRecomputesOnlyClosure(t *testing.T) {
	bench := newDemoBench("", `^1[3-9]\d{9}$`)
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		t.Fatal(err)
	}
	rep, err := bench.SetRuleEnabledAndRecompute("r_phone_bad", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Affected) != 2 || rep.Affected[0] != "r_phone_bad" || rep.Affected[1] != "r_phone_escalate" {
		t.Fatalf("affected closure wrong: %v", rep.Affected)
	}
	if rep.RecomputedCells != 28 {
		t.Fatalf("recomputed cells = %d, want 28", rep.RecomputedCells)
	}
	if rep.PreservedCells != 70 {
		t.Fatalf("preserved cells = %d, want 70", rep.PreservedCells)
	}
	if !rep.EscalationConflict || !rep.UnrelatedKept {
		t.Fatalf("flags wrong: escalation=%v kept=%v", rep.EscalationConflict, rep.UnrelatedKept)
	}
	rule, _ := bench.Store().GetRule("r_phone_bad")
	if rule.Enabled {
		t.Fatal("rule should be disabled in persisted store")
	}
}

func TestCycleBlocksRehearsal(t *testing.T) {
	store, _ := OpenStore("")
	bench := NewBench(store)
	_, _ = store.CreateRule(Rule{ID: "a", Enabled: true, Operator: OpDependency, DependsOn: []string{"b"}})
	_, _ = store.CreateRule(Rule{ID: "b", Enabled: true, Operator: OpDependency, DependsOn: []string{"a"}})
	_, err := bench.Rehearse(RehearseRequest{})
	var ae *APIError
	if !errors.As(err, &ae) || ae.Code != CodeCycleBlocked || ae.HTTP != 409 {
		t.Fatalf("cycle rehearsal should fail with cycle_blocked/409, got %v", err)
	}
	cycle, _ := ae.Details["cycle"].([]string)
	if len(cycle) != 3 || cycle[0] != "a" || cycle[2] != "a" {
		t.Fatalf("cycle path wrong: %v", cycle)
	}
}
