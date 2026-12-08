package dqrulebench

import (
	"strings"
	"testing"
)

func TestBuildReportAllChecksPass(t *testing.T) {
	report := BuildReport()
	if report.Service != ServiceName || report.Version != Version {
		t.Fatalf("unexpected service identity: %s %s", report.Service, report.Version)
	}
	if report.Status != "ok" || report.Total != 25 || report.Passed != 25 || report.Failed != 0 {
		t.Fatalf("report not fully passing: status=%s total=%d passed=%d failed=%d",
			report.Status, report.Total, report.Passed, report.Failed)
	}
	if len(report.Cases) != 18 {
		t.Fatalf("want 18 boundary cases, got %d", len(report.Cases))
	}
	if len(report.Scenarios) != 7 {
		t.Fatalf("want 7 scenarios, got %d", len(report.Scenarios))
	}
	for _, c := range report.Cases {
		if !c.OK {
			t.Errorf("boundary case %s failed: status=%s detail=%s err=%s", c.ID, c.Status, c.Detail, c.ActualError)
		}
	}
	wantDetails := map[string][]string{
		"循环依赖阻止演练":  {"cycle_blocked", "cycle=[rc_a rc_b rc_a]"},
		"关闭规则增量重算":  {"affected=[r_phone_bad r_phone_escalate]", "recomputed=28", "preserved=70", "escalationConflict=true", "unrelatedKept=true"},
		"修复后旧证据保留":  {"evidenceTotal=40", "phoneV1=2", "phoneV2=2"},
		"新增样例不覆盖预期": {"preserved=[r_name_empty]", "afterImport=true", "afterExplicit=true"},
		"删除对象阻断完成":  {"confirmCode=source_object_deleted", "invalidated=[rv-"},
		"检查点身份换新":   {"oldStatus=true", "fence=stale_task_identity", "gen=1", "invalidated=[run-"},
		"规则与样例分开保存": {"rules.json=true", "samples.json=true", "reload=true"},
	}
	for _, s := range report.Scenarios {
		if !s.OK || s.Status != "pass" {
			t.Errorf("scenario %s not passing: ok=%v detail=%s", s.Name, s.OK, s.Detail)
		}
		for _, token := range wantDetails[s.Name] {
			if !strings.Contains(s.Detail, token) {
				t.Errorf("scenario %s detail %q missing token %q", s.Name, s.Detail, token)
			}
		}
	}
}

func TestBoundaryCaseDetailsMatchContract(t *testing.T) {
	cases := RunBoundaryCases()
	byID := map[string]BoundaryCase{}
	for _, c := range cases {
		byID[c.ID] = c
	}
	checks := []struct {
		id        string
		hit       bool
		status    string
		detailSub string
	}{
		{"bc-age-0", false, "matched", "字段 age=0 超出区间 [0,120]=false"},
		{"bc-age-121", true, "matched", "超出区间 [0,120]=true，命中=true"},
		{"bc-age-text", false, "error", "字段 age 或区间边界不是数值"},
		{"bc-phone-valid", false, "matched", "匹配 /^1[3-9]\\d{9}$/=true"},
		{"bc-phone-empty", false, "matched", "跳过正则 regex_mismatch 校验"},
		{"bc-name-blank", true, "matched", "字段 name 为空=true"},
		{"bc-name-missing", true, "matched", "实际值=<nil>"},
		{"bc-name-50", false, "matched", "长度=50，阈值=50（len_gt），命中=false"},
		{"bc-name-51", true, "matched", "长度=51，阈值=50（len_gt），命中=true"},
		{"bc-email-bad", true, "matched", "命中=true"},
		{"bc-status-blocked", true, "matched", "与阈值 blocked 比较（eq），命中=true"},
		{"bc-status-active", false, "matched", "与阈值 blocked 比较（eq），命中=false"},
		{"bc-upstream-chain", true, "matched", "依赖规则 r_phone_bad 在该对象上命中=true"},
	}
	for _, tc := range checks {
		c, ok := byID[tc.id]
		if !ok {
			t.Errorf("missing case %s", tc.id)
			continue
		}
		if c.ActualHit != tc.hit || c.Status != tc.status || !c.OK {
			t.Errorf("%s: hit=%v status=%s ok=%v detail=%s", tc.id, c.ActualHit, c.Status, c.OK, c.Detail)
		}
		if !strings.Contains(c.Detail, tc.detailSub) {
			t.Errorf("%s detail %q does not contain %q", tc.id, c.Detail, tc.detailSub)
		}
	}
}

func TestCycleDetectionAndTopo(t *testing.T) {
	cycleRules := []Rule{
		{ID: "rc_a", Enabled: true, Operator: OpDependency, DependsOn: []string{"rc_b"}},
		{ID: "rc_b", Enabled: true, Operator: OpDependency, DependsOn: []string{"rc_a"}},
	}
	cycle := NewGraph(cycleRules).DetectCycle()
	if len(cycle) != 3 || cycle[0] != "rc_a" || cycle[1] != "rc_b" || cycle[2] != "rc_a" {
		t.Fatalf("unexpected cycle path: %v", cycle)
	}

	dag := []Rule{
		{ID: "up", Enabled: true, Operator: OpEmpty, Field: "n"},
		{ID: "mid", Enabled: true, Operator: OpDependency, DependsOn: []string{"up"}},
		{ID: "down", Enabled: true, Operator: OpDependency, DependsOn: []string{"mid", "up"}},
	}
	g := NewGraph(dag)
	if c := g.DetectCycle(); c != nil {
		t.Fatalf("unexpected cycle: %v", c)
	}
	order, err := g.TopoOrder()
	if err != nil {
		t.Fatal(err)
	}
	rank := map[string]int{}
	for i, id := range order {
		rank[id] = i
	}
	if !(rank["up"] < rank["mid"] && rank["mid"] < rank["down"]) {
		t.Fatalf("topo order wrong: %v", order)
	}
	closure := g.DownstreamClosure("up")
	if len(closure) != 3 {
		t.Fatalf("closure of up should include all three, got %v", closure)
	}
	closureMid := g.DownstreamClosure("mid")
	if len(closureMid) != 2 || closureMid[0] != "mid" || closureMid[1] != "down" {
		t.Fatalf("closure of mid wrong: %v", closureMid)
	}
}
