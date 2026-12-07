package flow

import "testing"

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s := NewStore()
	SeedMock(s, 42)
	return s
}

func TestSeedDeterministic(t *testing.T) {
	a, b := newTestStore(t), newTestStore(t)
	ca, _ := a.Calc("FLOW-002")
	cb, _ := b.Calc("FLOW-002")
	for k, v := range ca.Inventory {
		if cb.Inventory[k] != v {
			t.Fatalf("seed not deterministic at %s: %v vs %v", k, v, cb.Inventory[k])
		}
	}
}

func TestSubstituteCreatesVersionAndPartialRecalc(t *testing.T) {
	s := newTestStore(t)
	before, _ := s.Calc("FLOW-001")
	nv, calc, err := s.Substitute("FLOW-001", "N2", 0, "test")
	if err != nil {
		t.Fatal(err)
	}
	if nv.Version != 2 {
		t.Fatalf("expected version 2, got %d", nv.Version)
	}
	// 只重算 N2 及之后的节点
	if len(calc.AffectedIDs) != 3 || calc.AffectedIDs[0] != "N2" {
		t.Fatalf("expected affected [N2 N3 N4], got %v", calc.AffectedIDs)
	}
	// N1 结果复用，不受影响
	if calc.Nodes[0].Affected {
		t.Fatal("N1 should not be affected")
	}
	if calc.Nodes[0].OutputQty != before.Nodes[0].OutputQty {
		t.Fatal("N1 output changed unexpectedly")
	}
	// N2 改用回收粉：消耗 300*0.8=240 MAT-POWDER-B
	if calc.Nodes[1].InputID != "MAT-POWDER-B" || calc.Nodes[1].InputQty != 240 {
		t.Fatalf("unexpected N2 input: %+v", calc.Nodes[1])
	}
	// 历史版本仍可查看
	f := s.Flows["FLOW-001"]
	if len(f.Versions) != 2 || f.Versions[0].Version != 1 {
		t.Fatal("old version path lost")
	}
}

func TestRollbackRestoresInventoryKeepsHistory(t *testing.T) {
	s := newTestStore(t)
	base, _ := s.Calc("FLOW-001")
	if _, _, err := s.Substitute("FLOW-001", "N1", 0, "test"); err != nil {
		t.Fatal(err)
	}
	calc, err := s.Rollback("FLOW-001", 1)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range base.Inventory {
		if calc.Inventory[k] != v {
			t.Fatalf("rollback inventory mismatch at %s: %v vs %v", k, v, calc.Inventory[k])
		}
	}
	f := s.Flows["FLOW-001"]
	if len(f.Versions) != 3 || f.Versions[2].Reason != "rollback" {
		t.Fatalf("history lost after rollback: %d versions", len(f.Versions))
	}
	if len(s.Records) != 3 {
		t.Fatal("records deleted after rollback")
	}
}

func TestRecordsImmutable(t *testing.T) {
	s := newTestStore(t)
	if err := s.DeleteRecord("REC-0001"); err != ErrRecordImmutable {
		t.Fatal("expected immutable error")
	}
}

func TestBranchProcessValidation(t *testing.T) {
	cases := []BranchProcessRequest{
		{Source: "", Version: 1, FailedNode: "N1"},
		{Source: "s", Version: 0, FailedNode: "N1"},
		{Source: "s", Version: 1, FailedNode: ""},
		{},
	}
	for i, c := range cases {
		if len(c.Validate()) == 0 {
			t.Fatalf("case %d should be invalid", i)
		}
	}
	ok := BranchProcessRequest{Source: "s", Version: 1, FailedNode: "N1"}
	if len(ok.Validate()) != 0 {
		t.Fatal("valid request rejected")
	}
}

func TestBoundaryZeroLossAndZeroNet(t *testing.T) {
	s := newTestStore(t)
	calc, _ := s.Calc("FLOW-001")
	// N1 零损耗：产出 400
	if calc.Nodes[0].LossQty != 0 || calc.Nodes[0].OutputQty != 400 {
		t.Fatalf("zero-loss node wrong: %+v", calc.Nodes[0])
	}
	// N2 损耗=产出：净产出 0
	if calc.Nodes[1].OutputQty != 0 {
		t.Fatalf("zero-net node wrong: %+v", calc.Nodes[1])
	}
}
