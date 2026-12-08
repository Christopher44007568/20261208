package dqrulebench

import (
	"fmt"
	"os"
	"path/filepath"
)

func scenarioCycle() ScenarioReport {
	steps := []string{
		"保存 A→B、B→A 的循环依赖",
		"调用 POST /api/rehearsals",
		"期望 409 cycle_blocked 且返回环路径",
	}
	store, err := OpenStore("")
	if err != nil {
		return passScenario("循环依赖阻止演练", "依赖图含环时演练不得执行", steps, err.Error(), false)
	}
	bench := NewBench(store)
	_, _ = store.CreateRule(Rule{ID: "rc_a", Name: "循环规则 A", Enabled: true, Operator: OpDependency, DependsOn: []string{"rc_b"}})
	_, _ = store.CreateRule(Rule{ID: "rc_b", Name: "循环规则 B", Enabled: true, Operator: OpDependency, DependsOn: []string{"rc_a"}})

	_, runErr := bench.Rehearse(RehearseRequest{})
	ae, ok := AsAPIError(runErr)
	if !ok || ae.Code != CodeCycleBlocked || ae.HTTP != 409 {
		return passScenario("循环依赖阻止演练", "依赖图含环时演练不得执行", steps,
			fmt.Sprintf("expected cycle_blocked, got %v", runErr), false)
	}
	cycle, _ := ae.Details["cycle"].([]string)
	detail := fmt.Sprintf("blocked code=%s cycle=%s", ae.Code, bracket(cycle))
	ok = len(cycle) == 3 && cycle[0] == "rc_a" && cycle[1] == "rc_b" && cycle[2] == "rc_a"
	return passScenario("循环依赖阻止演练", "依赖图含环时演练不得执行", steps, detail, ok)
}

func scenarioIncremental() ScenarioReport {
	steps := []string{
		"首次全量演练",
		"关闭 r_phone_bad",
		"检查受影响闭包与缓存计数",
	}
	bench := newDemoBench("", `^1[3-9]\d{9}$`)
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		return passScenario("关闭规则增量重算", "关闭上游规则只重算自身与下游依赖，无关单元计数不变", steps, err.Error(), false)
	}
	rep, err := bench.SetRuleEnabledAndRecompute("r_phone_bad", false)
	if err != nil {
		return passScenario("关闭规则增量重算", "关闭上游规则只重算自身与下游依赖，无关单元计数不变", steps, err.Error(), false)
	}
	detail := fmt.Sprintf("affected=%s recomputed=%d preserved=%d escalationConflict=%t unrelatedKept=%t",
		bracket(rep.Affected), rep.RecomputedCells, rep.PreservedCells, rep.EscalationConflict, rep.UnrelatedKept)
	ok := len(rep.Affected) == 2 && rep.Affected[0] == "r_phone_bad" && rep.Affected[1] == "r_phone_escalate" &&
		rep.RecomputedCells == 28 && rep.PreservedCells == 70 &&
		rep.EscalationConflict && rep.UnrelatedKept
	return passScenario("关闭规则增量重算", "关闭上游规则只重算自身与下游依赖，无关单元计数不变", steps, detail, ok)
}

func scenarioEvidence() ScenarioReport {
	steps := []string{
		"首次演练产生 v1 证据",
		"编辑修复 r_phone_bad（版本+1）",
		"再次演练",
		"核对 v1 证据仍在且新增 v2 证据",
	}
	// v1 deliberately lacks the trailing anchor; the fix adds it. Hit counts
	// on the fixed sample set are unchanged, so versioned evidence is clear.
	bench := newDemoBench("", `^1[3-9]\d{9}`)
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		return passScenario("修复后旧证据保留", "修复规则后旧失败证据以旧版本快照继续保留，新证据追加", steps, err.Error(), false)
	}
	old, _ := bench.Store().GetRule("r_phone_bad")
	fixed := old
	fixed.Params = map[string]any{"pattern": `^1[3-9]\d{9}$`}
	if _, err := bench.Store().EditRule("r_phone_bad", fixed); err != nil {
		return passScenario("修复后旧证据保留", "修复规则后旧失败证据以旧版本快照继续保留，新证据追加", steps, err.Error(), false)
	}
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		return passScenario("修复后旧证据保留", "修复规则后旧失败证据以旧版本快照继续保留，新证据追加", steps, err.Error(), false)
	}

	allEvidence := bench.EvidenceLog("")
	evs := bench.EvidenceLog("r_phone_bad")
	v1, v2 := 0, 0
	v1PatternKept := false
	v2PatternFixed := false
	for _, ev := range evs {
		switch ev.RuleVersion {
		case 1:
			v1++
			if p, _ := ev.RuleSnapshot.Params["pattern"].(string); p == `^1[3-9]\d{9}` {
				v1PatternKept = true
			}
		case 2:
			v2++
			if p, _ := ev.RuleSnapshot.Params["pattern"].(string); p == `^1[3-9]\d{9}$` {
				v2PatternFixed = true
			}
		}
	}
	detail := fmt.Sprintf("evidenceTotal=%d phoneV1=%d phoneV2=%d", len(allEvidence), v1, v2)
	ok := len(allEvidence) == 40 && v1 == 2 && v2 == 2 && v1PatternKept && v2PatternFixed
	return passScenario("修复后旧证据保留", "修复规则后旧失败证据以旧版本快照继续保留，新证据追加", steps, detail, ok)
}

func scenarioExpectations() ScenarioReport {
	steps := []string{
		"建样例并保存预期 r_name_empty",
		"导入同 ID 且携带不同预期",
		"核对预期未被覆盖",
		"显式 SetExpected 可更新",
	}
	store, err := OpenStore("")
	if err != nil {
		return passScenario("新增样例不覆盖预期", "重复导入同 ID 样例时保留已有预期，只有显式预期接口可改", steps, err.Error(), false)
	}
	_, _ = store.CreateRule(Rule{ID: "r_name_empty", Name: "姓名为空", Enabled: true, Operator: OpEmpty, Field: "name"})
	_, _ = store.AddSample(Sample{
		ID: "s-name-1", Name: "空白姓名样例",
		Object:   DataObject{ID: "obj-name-1", Fields: map[string]any{"name": "   "}},
		Expected: map[string]bool{},
	})
	if err := store.SetExpected("s-name-1", "r_name_empty", true); err != nil {
		return passScenario("新增样例不覆盖预期", "重复导入同 ID 样例时保留已有预期，只有显式预期接口可改", steps, err.Error(), false)
	}
	imp, err := store.ImportSamples([]Sample{{
		ID:     "s-name-1",
		Name:   "空白姓名样例（重复导入）",
		Object: DataObject{ID: "obj-name-1", Fields: map[string]any{"name": "Alice"}},
		Expected: map[string]bool{
			"r_name_empty": false, // conflicting payload expectation must be ignored
		},
	}})
	if err != nil {
		return passScenario("新增样例不覆盖预期", "重复导入同 ID 样例时保留已有预期，只有显式预期接口可改", steps, err.Error(), false)
	}
	afterImport, _ := store.GetSample("s-name-1")
	preserved := afterImport.Expected["r_name_empty"] == true
	if err := store.SetExpected("s-name-1", "r_name_empty", false); err != nil {
		return passScenario("新增样例不覆盖预期", "重复导入同 ID 样例时保留已有预期，只有显式预期接口可改", steps, err.Error(), false)
	}
	afterExplicit, _ := store.GetSample("s-name-1")
	explicitUpdated := afterExplicit.Expected["r_name_empty"] == false

	detail := fmt.Sprintf("preserved=%s afterImport=%t afterExplicit=%t importPreserved=%d",
		bracket(imp.PreservedRules), preserved, explicitUpdated, imp.PreservedExpects)
	ok := preserved && explicitUpdated && len(imp.PreservedRules) == 1 && imp.PreservedRules[0] == "r_name_empty"
	return passScenario("新增样例不覆盖预期", "重复导入同 ID 样例时保留已有预期，只有显式预期接口可改", steps, detail, ok)
}

func scenarioSeparateStore() ScenarioReport {
	steps := []string{
		"初始化数据目录",
		"检查 rules.json",
		"检查 samples.json",
	}
	dir, err := os.MkdirTemp("", "dqbench-store-*")
	if err != nil {
		return passScenario("规则与样例分开保存", "规则编辑与固定样例写入不同 JSON 文件", steps, err.Error(), false)
	}
	defer os.RemoveAll(dir)

	store, err := OpenStore(dir)
	if err != nil {
		return passScenario("规则与样例分开保存", "规则编辑与固定样例写入不同 JSON 文件", steps, err.Error(), false)
	}
	_, _ = store.CreateRule(Rule{ID: "r_demo", Name: "演示规则", Enabled: true, Operator: OpEmpty, Field: "name"})
	_, _ = store.AddSample(Sample{ID: "s_demo", Object: DataObject{ID: "obj_demo", Fields: map[string]any{"name": ""}}})

	rulesPath := filepath.Join(dir, rulesFileName)
	samplesPath := filepath.Join(dir, samplesFileName)
	rulesBytes, rErr := os.ReadFile(rulesPath)
	samplesBytes, sErr := os.ReadFile(samplesPath)
	rulesOK := rErr == nil && contains(string(rulesBytes), "r_demo") && !contains(string(rulesBytes), "s_demo")
	samplesOK := sErr == nil && contains(string(samplesBytes), "s_demo") && !contains(string(samplesBytes), "r_demo")

	// Reopening the directory reloads both files independently.
	reopened, err := OpenStore(dir)
	reloadOK := err == nil
	if reloadOK {
		_, hasRule := reopened.GetRule("r_demo")
		_, hasSample := reopened.GetSample("s_demo")
		reloadOK = hasRule && hasSample
	}

	detail := fmt.Sprintf("rules.json=%t samples.json=%t reload=%t dir=%s", rulesOK, samplesOK, reloadOK, dir)
	return passScenario("规则与样例分开保存", "规则编辑与固定样例写入不同 JSON 文件", steps, detail, rulesOK && samplesOK && reloadOK)
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (indexOf(haystack, needle) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
