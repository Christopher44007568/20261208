package engine

import "testing"

func TestSampleTraceDefaultPath(t *testing.T) {
	graph := SampleGraph(1)
	trace, err := Evaluate(graph, SampleVariables())
	if err != nil {
		t.Fatalf("求值失败: %v", err)
	}

	wantNodes := []string{
		"n_start",
		"n_high_amount",
		"n_vip",
		"n_result_vip_high",
	}
	if len(trace.Steps) != len(wantNodes) {
		t.Fatalf("步骤数 = %d, 期望 %d", len(trace.Steps), len(wantNodes))
	}
	for i, id := range wantNodes {
		if trace.Steps[i].NodeID != id {
			t.Fatalf("步骤 %d 节点 = %s, 期望 %s", i, trace.Steps[i].NodeID, id)
		}
	}
	if trace.ResultNodeID != "n_result_vip_high" {
		t.Fatalf("结果节点 = %s", trace.ResultNodeID)
	}
	if trace.ResultValue != "240" {
		t.Fatalf("结果值 = %s, 期望 240", trace.ResultValue)
	}
	if len(trace.HitNodeIDs) != len(wantNodes) {
		t.Fatalf("命中节点数不匹配: %v", trace.HitNodeIDs)
	}
}

func TestReplayWithEditedVariablesRegeneratesPath(t *testing.T) {
	graph := SampleGraph(1)
	originalVars := SampleVariables()

	trace, err := Evaluate(graph, map[string]any{"amount": 300.0, "vip": false})
	if err != nil {
		t.Fatalf("求值失败: %v", err)
	}
	wantNodes := []string{
		"n_start",
		"n_high_amount",
		"n_mid_amount",
		"n_result_none",
	}
	for i, id := range wantNodes {
		if trace.Steps[i].NodeID != id {
			t.Fatalf("步骤 %d 节点 = %s, 期望 %s", i, trace.Steps[i].NodeID, id)
		}
	}
	if trace.ResultNodeID != "n_result_none" || trace.ResultValue != "0" {
		t.Fatalf("重放结果错误: %s = %s", trace.ResultNodeID, trace.ResultValue)
	}

	if originalVars["amount"] != 1200.0 {
		t.Fatalf("原始变量被修改: %v", originalVars)
	}
	if graph.Vars["amount"] != 1200.0 {
		t.Fatalf("规则图原始数据被修改: %v", graph.Vars)
	}
}

func TestConditionMatchedFlags(t *testing.T) {
	graph := SampleGraph(1)
	trace, err := Evaluate(graph, map[string]any{"amount": 700.0, "vip": false})
	if err != nil {
		t.Fatalf("求值失败: %v", err)
	}
	flags := map[string]bool{}
	for _, step := range trace.Steps {
		if step.Matched != nil {
			flags[step.NodeID] = *step.Matched
		}
	}
	if flags["n_high_amount"] != false {
		t.Fatal("大额判断应为 false")
	}
	if flags["n_mid_amount"] != true {
		t.Fatal("中额判断应为 true")
	}
	if trace.ResultNodeID != "n_result_mid" || trace.ResultValue != "35" {
		t.Fatalf("中额结果错误: %s = %s", trace.ResultNodeID, trace.ResultValue)
	}
}

func TestDeterministicReplay(t *testing.T) {
	graph := SampleGraph(1)
	first, err := Evaluate(graph, SampleVariables())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Evaluate(graph, SampleVariables())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Steps) != len(second.Steps) || first.ResultValue != second.ResultValue {
		t.Fatal("相同输入的两次求值结果不一致")
	}
}

func TestGraphImmutabilityAfterEvaluation(t *testing.T) {
	graph := SampleGraph(1)
	nodeCount := len(graph.Nodes)
	edgeCount := len(graph.Edges)
	if _, err := Evaluate(graph, SampleVariables()); err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != nodeCount || len(graph.Edges) != edgeCount {
		t.Fatal("求值过程修改了规则图结构")
	}
}
