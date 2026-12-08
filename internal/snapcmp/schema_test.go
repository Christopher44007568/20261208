package snapcmp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateCleanSnapshot(t *testing.T) {
	doc := map[string]any{
		"id":            "snap-clean",
		"label":         "干净快照",
		"schemaVersion": SchemaVersion,
		"state": map[string]any{
			"route": map[string]any{
				"hash": "#/orders?tab=all", "path": "/orders",
				"query": map[string]any{"tab": "all"},
			},
			"filters":  map[string]any{"keyword": "星河", "status": "pending", "channel": "web"},
			"expanded": []any{"ORD-1", "ORD-2"},
			"formDraft": map[string]any{
				"customer": "星河科技", "product": "席位", "quantity": float64(3),
				"priority": "high", "note": "备注",
			},
			"scroll": map[string]any{"worklist": float64(120), "page": float64(8)},
		},
	}
	data, _ := json.Marshal(doc)
	res := ValidateJSON(data)
	if !res.OK {
		t.Fatalf("干净快照应无问题，实际 issues: %+v", res.Issues)
	}
	if res.State.Filters.Keyword != "星河" || res.State.FormDraft.Quantity != 3 {
		t.Fatalf("清洗状态值不正确: %+v", res.State)
	}
	if len(res.State.Expanded) != 2 || res.State.Route.Query["tab"] != "all" {
		t.Fatalf("数组/查询参数未正确保留: %+v", res.State)
	}
}

func TestValidateCorruptSampleLocatesEachField(t *testing.T) {
	corrupt := `{
  "id": "snap-corrupt", "label": "损坏样例", "schemaVersion": "snapcmp/1",
  "state": {
    "route": {"hash": "/orders", "path": "orders", "query": {"tab": 123}},
    "filters": {"keyword": "x", "status": "archived", "channel": "web"},
    "expanded": ["ORD-1001", 7],
    "formDraft": {"customer": "C", "product": "P", "quantity": "很多", "priority": "urgent", "note": ""},
    "scroll": {"worklist": -5, "page": 0}
  }
}`
	res := ValidateJSON([]byte(corrupt))
	if res.OK {
		t.Fatal("损坏样例校验应返回 OK=false")
	}
	gotPaths := map[string]bool{}
	for _, issue := range res.Issues {
		gotPaths[issue.Path] = true
	}
	want := []string{
		"route.hash", "route.path", "route.query.tab",
		"filters.status", "expanded[1]",
		"formDraft.quantity", "formDraft.priority", "scroll.worklist",
	}
	for _, p := range want {
		if !gotPaths[p] {
			t.Errorf("损坏未定位到字段 %s；实际路径集合: %v", p, gotPaths)
		}
	}
	// 每个问题都必须带中文说明，定位信息不能只有路径。
	for _, issue := range res.Issues {
		if strings.TrimSpace(issue.Message) == "" {
			t.Errorf("字段 %s 的问题缺少说明", issue.Path)
		}
	}
	// 损坏字段单独隔离后回退默认值，不影响其余合法字段。
	if res.State.Filters.Status != "" {
		t.Errorf("损坏的 status 应回退默认空值，实际 %q", res.State.Filters.Status)
	}
	if res.State.FormDraft.Quantity != 1 {
		t.Errorf("损坏的 quantity 应回退默认 1，实际 %d", res.State.FormDraft.Quantity)
	}
	if res.State.Filters.Keyword != "x" || res.State.FormDraft.Customer != "C" {
		t.Errorf("合法字段被损坏字段牵连: %+v", res.State)
	}
	if !contains(res.CorruptPaths, "filters.status") || !contains(res.CorruptPaths, "formDraft.quantity") {
		t.Errorf("CorruptPaths 未归并到契约字段: %v", res.CorruptPaths)
	}
}

func TestValidateJSONSyntaxErrorPointsAtRoot(t *testing.T) {
	res := ValidateJSON([]byte(`{"state": {`))
	if res.OK || len(res.Issues) != 1 || res.Issues[0].Path != "$" {
		t.Fatalf("语法错误应定位到 $，实际: %+v", res.Issues)
	}
	if res.Issues[0].Code != "json_syntax" {
		t.Fatalf("错误码应为 json_syntax，实际 %s", res.Issues[0].Code)
	}
}

func TestValidateMissingStateReportsFields(t *testing.T) {
	res := ValidateJSON([]byte(`{"id":"snap-x","label":"缺 state"}`))
	paths := map[string]bool{}
	for _, issue := range res.Issues {
		paths[issue.Path] = true
	}
	if !paths["state"] {
		t.Fatalf("应报告 state 对象缺失: %v", paths)
	}
	if !paths["filters.status"] || !paths["formDraft.note"] {
		t.Fatalf("缺失 state 时应逐字段报告缺失: %v", paths)
	}
}

func TestValidateDirectStateDocument(t *testing.T) {
	// 不带信封、直接是 PageState 的文档也应能校验。
	doc := `{"route":{"hash":"#/x","path":"/x","query":{}},"filters":{"keyword":"","status":"","channel":""},
	"expanded":[],"formDraft":{"customer":"","product":"","quantity":2,"priority":"low","note":""},
	"scroll":{"worklist":0,"page":0}}`
	res := ValidateJSON([]byte(doc))
	if !res.OK {
		t.Fatalf("直接状态文档应合法: %+v", res.Issues)
	}
}
