package builder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func loadTestSamples(t *testing.T) SampleData {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "samples.json"))
	if err != nil {
		t.Fatalf("read samples: %v", err)
	}
	var data SampleData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("parse samples: %v", err)
	}
	if len(data.Records) != 24 {
		t.Fatalf("expected 24 records, got %d", len(data.Records))
	}
	return data
}

func defaultTestQuery() Query {
	return Query{
		Version: 1,
		Name:    "default",
		Root: Node{
			ID: "root", Kind: "group", Logic: "and",
			Children: []Node{
				{
					ID: "g_channel_or", Kind: "group", Logic: "or",
					Children: []Node{
						{ID: "c_channel", Kind: "condition", Field: "channel", Operator: "in", Values: []string{"web", "app"}},
						{ID: "c_status", Kind: "condition", Field: "status", Operator: "eq", Value: "paid"},
					},
				},
				{ID: "c_amount", Kind: "condition", Field: "amount", Operator: "between", Min: "200", Max: "1000"},
				{ID: "c_age", Kind: "condition", Field: "age", Operator: "between", Min: "25", Max: "45"},
				{ID: "c_score", Kind: "condition", Field: "score", Operator: "gte", Value: "70"},
			},
		},
	}
}

func TestEvaluateDefaultQueryMatchesJavaScriptEngine(t *testing.T) {
	data := loadTestSamples(t)
	result := EvaluateQuery(data, defaultTestQuery())
	if result.Count != 8 {
		t.Fatalf("expected 8 matches, got %d: %v", result.Count, result.MatchedIDs)
	}
	if len(result.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %+v", result.Diagnostics)
	}
	want := []string{"ORD-1001", "ORD-1002", "ORD-1005", "ORD-1006", "ORD-1012", "ORD-1013", "ORD-1017", "ORD-1024"}
	if len(result.MatchedIDs) != len(want) {
		t.Fatalf("expected IDs %v, got %v", want, result.MatchedIDs)
	}
	for i := range want {
		if result.MatchedIDs[i] != want[i] {
			t.Fatalf("matched IDs mismatch at %d: want %v got %v", i, want, result.MatchedIDs)
		}
	}
}

func TestCycleDiagnosticUsesClosingReferencePath(t *testing.T) {
	data := loadTestSamples(t)
	query := Query{Root: Node{ID: "root", Kind: "group", Logic: "and", Children: []Node{
		{ID: "g_cycle_a", Kind: "group", Logic: "and", Children: []Node{
			{ID: "c_score", Kind: "condition", Field: "score", Operator: "gte", Value: "70"},
			{ID: "r_to_b", Kind: "reference", RefID: "g_cycle_b"},
		}},
		{ID: "g_cycle_b", Kind: "group", Logic: "or", Children: []Node{
			{ID: "c_status", Kind: "condition", Field: "status", Operator: "eq", Value: "paid"},
			{ID: "r_to_a", Kind: "reference", RefID: "g_cycle_a"},
		}},
	}}}
	validation := ValidateQueryWithFields(query, data.Fields)
	var cycle *Diagnostic
	for i := range validation.Diagnostics {
		if validation.Diagnostics[i].Code == "cyclic_dependency" {
			cycle = &validation.Diagnostics[i]
		}
	}
	if cycle == nil {
		t.Fatalf("expected cyclic diagnostic, got %+v", validation.Diagnostics)
	}
	if cycle.NodeID != "r_to_a" || cycle.Path != "root.children[1].children[1]" {
		t.Fatalf("unexpected cycle location: %+v", cycle)
	}
	result := EvaluateQuery(data, query)
	if !result.Blocked || result.Count != 0 {
		t.Fatalf("cycle should block evaluation, blocked=%v count=%d", result.Blocked, result.Count)
	}
}

func TestInvalidRangeAndEmptyGroupPaths(t *testing.T) {
	data := loadTestSamples(t)
	query := Query{Root: Node{ID: "root", Kind: "group", Logic: "and", Children: []Node{
		{ID: "g_empty", Kind: "group", Logic: "and", Children: []Node{}},
		{ID: "c_bad_age", Kind: "condition", Field: "age", Operator: "between", Min: "abc", Max: "40"},
	}}}
	validation := ValidateQueryWithFields(query, data.Fields)
	foundEmpty, foundInvalid := false, false
	for _, diagnostic := range validation.Diagnostics {
		if diagnostic.Code == "empty_group" && diagnostic.Path == "root.children[0]" && diagnostic.NodeID == "g_empty" {
			foundEmpty = true
		}
		if diagnostic.Code == "invalid_number" && diagnostic.Path == "root.children[1]" && diagnostic.FieldPath == "root.children[1].min" {
			foundInvalid = true
		}
	}
	if !foundEmpty || !foundInvalid {
		t.Fatalf("missing path diagnostics: %+v", validation.Diagnostics)
	}
}
