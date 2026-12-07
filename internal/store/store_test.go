package store

import (
	"testing"

	"routeconstraint/internal/graph"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	g, err := graph.Sample()
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	return New(g)
}

func req(role string, minute int) graph.SearchRequest {
	return graph.SearchRequest{Origin: "WH", Destination: "G", K: 3,
		FilterRequest: graph.FilterRequest{Role: role, Minute: minute}}
}

func pathUses(paths []graph.Path, nodeID string) bool {
	for _, p := range paths {
		for _, n := range p.Nodes {
			if n == nodeID {
				return true
			}
		}
	}
	return false
}

// 关闭路线点后所有受影响路径立即重算，且不再经过该点。
func TestCloseWaypointRecomputesRoutes(t *testing.T) {
	s := newTestStore(t)
	before, cached, _ := s.Search(req("vip", 600))
	if cached || len(before.Candidates) == 0 {
		t.Fatalf("first search should miss cache, got cached=%v n=%d",
			cached, len(before.Candidates))
	}

	if !s.CloseWaypoint("A") {
		t.Fatal("close A should succeed")
	}
	after, cached2, _ := s.Search(req("vip", 600))
	if cached2 {
		t.Fatal("cache must be invalidated after closing a waypoint")
	}
	if pathUses(after.Candidates, "A") {
		t.Fatalf("no recomputed route may pass closed A: %+v", after.Candidates)
	}
}

// 恢复路线点后旧缓存失效，且重新可以经过该点。
func TestRestoreWaypointInvalidatesCache(t *testing.T) {
	s := newTestStore(t)
	s.CloseWaypoint("A")
	closed, _, _ := s.Search(req("vip", 600))
	if pathUses(closed.Candidates, "A") {
		t.Fatal("closed A must be absent from routes")
	}
	if !s.RestoreWaypoint("A") {
		t.Fatal("restore A should succeed")
	}
	restored, cached, _ := s.Search(req("vip", 600))
	if cached {
		t.Fatal("restore must invalidate cached search results")
	}
	if !pathUses(restored.Candidates, "A") {
		t.Fatalf("after restore, routes through A should return: %+v", restored.Candidates)
	}
}

// 折叠节点不改变图语义：搜索结果与图哈希在折叠前后完全一致。
func TestFoldDoesNotChangeSemantics(t *testing.T) {
	s := newTestStore(t)
	before, _, _ := s.Search(req("vip", 600))
	hashBefore := s.GraphHash()

	if !s.SetFolded("C", true) || !s.SetFolded("E", true) {
		t.Fatal("fold should succeed")
	}
	after, cached, _ := s.Search(req("vip", 600))
	if !cached {
		t.Fatal("fold must not invalidate search cache")
	}
	if s.GraphHash() != hashBefore {
		t.Fatal("graph hash must be unchanged after folding")
	}
	if len(after.Candidates) != len(before.Candidates) {
		t.Fatalf("fold changed candidate count: %d -> %d",
			len(before.Candidates), len(after.Candidates))
	}
	for i := range before.Candidates {
		if nodeKeyOf(before.Candidates[i].Nodes) != nodeKeyOf(after.Candidates[i].Nodes) {
			t.Fatalf("fold changed candidate %d semantics", i)
		}
	}
}

func nodeKeyOf(nodes []string) string {
	out := ""
	for i, n := range nodes {
		if i > 0 {
			out += ">"
		}
		out += n
	}
	return out
}

// 并发修改多个对象时，重入只恢复对应对象的草稿，草稿互不串台。
func TestDraftIsolationBetweenObjects(t *testing.T) {
	s := newTestStore(t)
	s.SaveDraft(Draft{ObjectID: "obj-1",
		Search: req("guest", 480), Selected: 1, Note: "guest plan"})
	s.SaveDraft(Draft{ObjectID: "obj-2",
		Search: req("vip", 900), Selected: 0, Note: "vip plan"})

	d1, ok := s.GetDraft("obj-1")
	if !ok || d1.Search.Role != "guest" || d1.Note != "guest plan" {
		t.Fatalf("obj-1 draft mismatch: %+v", d1)
	}
	d2, ok := s.GetDraft("obj-2")
	if !ok || d2.Search.Role != "vip" || d2.Search.Minute != 900 {
		t.Fatalf("obj-2 draft mismatch: %+v", d2)
	}
	if _, ok := s.GetDraft("obj-3"); ok {
		t.Fatal("obj-3 must not inherit any other object's draft")
	}
	if len(s.ListDrafts()) != 2 {
		t.Fatal("expected exactly two isolated drafts")
	}
}

// 失败分支候选可重复验证：同一候选重复验证结果稳定；
// 关闭相关点后再次验证应反映最新图状态。
func TestFailureCandidateRepeatedVerification(t *testing.T) {
	s := newTestStore(t)
	candidates := s.DiagnoseFailures(req("vip", 900))
	if len(candidates) == 0 {
		t.Fatal("expected failure branch candidates at minute 900")
	}
	first := candidates[0]

	v1, ok := s.VerifyFailure(first.ID)
	if !ok || !v1.Recheckable {
		t.Fatalf("verify should resolve candidate: %+v", v1)
	}
	v2, _ := s.VerifyFailure(first.ID)
	if v1.StillFailing != v2.StillFailing || v1.CurrentReason != v2.CurrentReason {
		t.Fatal("repeated verification must return identical results")
	}
	if !v1.HashMatches {
		t.Fatal("fresh diagnosis hash must match current graph hash")
	}

	// 改变图状态后重新验证，结果应随状态变化且可再次重复。
	s.CloseWaypoint("D")
	v3, _ := s.VerifyFailure(first.ID)
	v4, _ := s.VerifyFailure(first.ID)
	if v3.StillFailing != v4.StillFailing || v3.GraphHash != v4.GraphHash {
		t.Fatal("post-mutation verification must remain repeatable")
	}
}

// 搜索缓存命中：相同上下文第二次搜索应直接命中版本化缓存。
func TestSearchCacheHit(t *testing.T) {
	s := newTestStore(t)
	s.Search(req("vip", 600))
	_, cached, _ := s.Search(req("vip", 600))
	if !cached {
		t.Fatal("identical search context should hit cache")
	}
}

// 并发修改：多个对象同时保存草稿、同时关闭/恢复路线点并搜索，
// 存储层必须保持线程安全，且每个对象只读到自己的草稿。
func TestConcurrentModifications(t *testing.T) {
	s := newTestStore(t)
	done := make(chan struct{})

	for w := 0; w < 4; w++ {
		worker := w
		go func() {
			defer func() { done <- struct{}{} }()
			objectID := "obj-" + string(rune('a'+worker))
			for i := 0; i < 25; i++ {
				s.SaveDraft(Draft{ObjectID: objectID,
					Search: req("guest", 480+i), Selected: i % 3})
				s.CloseWaypoint("A")
				s.Search(req("vip", 600))
				s.RestoreWaypoint("A")
				d, ok := s.GetDraft(objectID)
				if !ok || d.ObjectID != objectID {
					t.Errorf("worker %d read foreign or missing draft", worker)
					return
				}
			}
		}()
	}
	for w := 0; w < 4; w++ {
		<-done
	}
	if len(s.ListDrafts()) != 4 {
		t.Fatalf("expected 4 isolated drafts, got %d", len(s.ListDrafts()))
	}
}
