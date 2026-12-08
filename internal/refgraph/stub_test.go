package refgraph_test

import (
	"errors"
	"strings"
	"testing"

	"refgraph-editor/internal/refgraph"
)

// stubRepository is a hand-written Go interface stub for
// refgraph.GraphRepository. It backs the updater with maps keyed by the same
// business number (BizNo) the domain uses, records every lookup, and can be
// programmed to fail commits so atomic rollback can be exercised locally.
type stubRepository struct {
	nodes       map[string]refgraph.Node
	refs        []refgraph.Reference
	lookups     []string
	replaceHits int
	commitErr   error
}

func newStubRepository(t *testing.T) *stubRepository {
	t.Helper()
	seed := refgraph.NewSeedGraph()
	s := &stubRepository{
		nodes: make(map[string]refgraph.Node, len(seed.Nodes)),
		refs:  append([]refgraph.Reference(nil), seed.References...),
	}
	for _, n := range seed.Nodes {
		s.nodes[n.BizNo] = n
	}
	return s
}

// NodeByBizNo matches data by the identical business number and returns a
// ReasonError explaining the anomaly when no record matches.
func (s *stubRepository) NodeByBizNo(bizNo string) (refgraph.Node, error) {
	s.lookups = append(s.lookups, bizNo)
	if n, ok := s.nodes[bizNo]; ok {
		return n, nil
	}
	return refgraph.Node{}, refgraph.NewReason(refgraph.ErrNotFound,
		"[stub] 业务编号 %q 在桩数据（章节/术语/附件）中匹配不到，异常原因：无此业务编号", bizNo)
}

func (s *stubRepository) Snapshot() refgraph.GraphData {
	nodes := make([]refgraph.Node, 0, len(s.nodes))
	for _, n := range s.nodes {
		nodes = append(nodes, n)
	}
	refs := append([]refgraph.Reference(nil), s.refs...)
	return refgraph.GraphData{
		Version:    1,
		Nodes:      nodes,
		References: refs,
		Health:     refgraph.BuildHealth(refs),
	}
}

func (s *stubRepository) Replace(next refgraph.GraphData) error {
	s.replaceHits++
	if s.commitErr != nil {
		return s.commitErr
	}
	s.nodes = make(map[string]refgraph.Node, len(next.Nodes))
	for _, n := range next.Nodes {
		s.nodes[n.BizNo] = n
	}
	s.refs = append([]refgraph.Reference(nil), next.References...)
	return nil
}

func TestInterfaceStubMatchesSameBusinessNumberAndGivesReason(t *testing.T) {
	stub := newStubRepository(t)

	n, err := stub.NodeByBizNo("TERM-001")
	if err != nil {
		t.Fatalf("stub lookup TERM-001 failed: %v", err)
	}
	if n.Name != "访问令牌" || n.Kind != refgraph.KindTerm {
		t.Fatalf("stub matched wrong record: %+v", n)
	}

	_, err = stub.NodeByBizNo("TERM-001 ")
	if err == nil {
		t.Fatal("whitespace business number must not match")
	}
	if re, ok := refgraph.AsReason(err); !ok || re.Code != refgraph.ErrNotFound {
		t.Fatalf("stub anomaly should be ReasonError not_found, got %v", err)
	} else if !strings.Contains(re.Reason, "TERM-001") || !strings.Contains(re.Reason, "匹配不到") {
		t.Fatalf("stub error lacks reason: %q", re.Reason)
	}

	_, err = stub.NodeByBizNo("MISSING-404")
	if err == nil || !strings.Contains(err.Error(), "MISSING-404") {
		t.Fatalf("missing biz should give a reason containing the biz no: %v", err)
	}
}

func TestUpdaterRunsAgainstInterfaceStub(t *testing.T) {
	stub := newStubRepository(t)
	u := refgraph.NewUpdater(stub)

	st := u.State()
	if st.Health.ValidCount != 4 || st.Health.CircularCount != 4 || st.Health.DanglingCount != 1 {
		t.Fatalf("stub-backed seed health wrong: %+v", st.Health)
	}

	res, _, err := u.Rename("CH-002", "登录与身份验证")
	if err != nil {
		t.Fatalf("rename against stub failed: %v", err)
	}
	if res.Updated[0].ReferenceID != "R-1001" {
		t.Fatalf("unexpected rename changes: %+v", res.Updated)
	}
	if stub.nodes["CH-002"].Name != "登录与身份验证" {
		t.Fatalf("stub did not receive renamed target: %+v", stub.nodes["CH-002"])
	}
	for _, r := range stub.refs {
		if r.ID == "R-1001" && r.Text != "登录与身份验证" {
			t.Fatalf("stub R-1001 text not updated: %q", r.Text)
		}
		if r.ID == "R-1004" && r.Text != "登录与认证" {
			t.Fatalf("circular R-1004 must be isolated in stub: %q", r.Text)
		}
	}
	if stub.replaceHits != 1 {
		t.Fatalf("expected exactly one atomic Replace, got %d", stub.replaceHits)
	}

	if _, _, err := u.Undo(); err != nil {
		t.Fatalf("undo against stub failed: %v", err)
	}
	if stub.nodes["CH-002"].Name != "登录与认证" {
		t.Fatalf("stub target not restored by undo: %+v", stub.nodes["CH-002"])
	}
}

func TestStubCommitFailureLeavesNoHalfCompletedGraph(t *testing.T) {
	stub := newStubRepository(t)
	stub.commitErr = errors.New("simulated storage step failure")
	u := refgraph.NewUpdater(stub)

	before := u.State()
	_, _, err := u.Rename("CH-002", "登录与身份验证")
	if err == nil {
		t.Fatal("failing commit must surface an error")
	}
	re, ok := refgraph.AsReason(err)
	if !ok || re.Code != refgraph.ErrRepository {
		t.Fatalf("commit failure should be ReasonError repository, got %v", err)
	}
	if !strings.Contains(re.Reason, "回滚") || !strings.Contains(re.Reason, "simulated storage step failure") {
		t.Fatalf("rollback reason missing cause: %q", re.Reason)
	}

	after := u.State()
	if after.Version != before.Version {
		t.Fatalf("version changed after failed commit: %d -> %d", before.Version, after.Version)
	}
	if after.CanUndo {
		t.Fatal("failed commit must not record an undo entry")
	}
	if n := stub.nodes["CH-002"]; n.Name != "登录与认证" {
		t.Fatalf("stub shows half-completed rename: %+v", n)
	}
	for _, r := range stub.refs {
		if r.ID == "R-1001" && r.Text != "登录与认证" {
			t.Fatalf("stub R-1001 half-updated: %q", r.Text)
		}
	}
}
