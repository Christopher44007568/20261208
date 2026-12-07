package graph

import "testing"

func testGraph(t *testing.T) *Graph {
	t.Helper()
	g, err := Sample()
	if err != nil {
		t.Fatalf("sample graph: %v", err)
	}
	return g
}

func searchReq(role string, minute int) SearchRequest {
	return SearchRequest{
		Origin: "WH", Destination: "G", K: 3,
		FilterRequest: FilterRequest{Role: role, Minute: minute},
	}
}

// 候选路线必须保留共同起终点，且按权重升序、互不重复。
func TestSearchCandidatesShareEndpoints(t *testing.T) {
	g := testGraph(t)
	resp := g.Search(searchReq("vip", 600))
	if len(resp.Candidates) < 2 {
		t.Fatalf("expected multiple candidates, got %d", len(resp.Candidates))
	}
	seen := map[string]bool{}
	var last float64
	for i, p := range resp.Candidates {
		if p.Nodes[0] != "WH" || p.Nodes[len(p.Nodes)-1] != "G" {
			t.Fatalf("candidate %d has wrong endpoints: %v", i, p.Nodes)
		}
		if seen[nodeKey(p.Nodes)] {
			t.Fatalf("duplicate candidate: %v", p.Nodes)
		}
		seen[nodeKey(p.Nodes)] = true
		if i > 0 && p.Weight < last {
			t.Fatalf("candidates not sorted by weight")
		}
		last = p.Weight
	}
}

// 容量与时段是独立过滤阶段：e5 零容量、e6 仅早高峰开放，
// 分别产生 capacity / window 拒绝原因。
func TestCapacityAndWindowFilteredSeparately(t *testing.T) {
	g := testGraph(t)
	resp := g.Search(searchReq("vip", 900))
	reasons := map[string]bool{}
	for _, rj := range resp.Rejects {
		reasons[rj.EdgeID+":"+rj.Reason] = true
	}
	if !reasons["e5:capacity"] {
		t.Errorf("expected e5 capacity rejection, got %v", reasons)
	}
	if !reasons["e6:window"] {
		t.Errorf("expected e6 window rejection at 900, got %v", reasons)
	}
	// 早高峰内 e6 不应再被时段拒绝。
	morning := g.Search(searchReq("vip", 600))
	for _, rj := range morning.Rejects {
		if rj.EdgeID == "e6" && rj.Reason == ReasonWindow {
			t.Errorf("e6 should be open at minute 600")
		}
	}
}

// 访问限制：匿名角色不能进入限制区 R，VIP 可以。
func TestAccessFilter(t *testing.T) {
	g := testGraph(t)
	guest := g.Search(searchReq("guest", 600))
	for _, p := range guest.Candidates {
		for _, id := range p.Nodes {
			if id == "R" {
				t.Fatalf("guest route must not enter restricted node R: %v", p.Nodes)
			}
		}
	}
	vip := g.Search(searchReq("vip", 600))
	foundR := false
	for _, p := range vip.Candidates {
		for _, id := range p.Nodes {
			if id == "R" {
				foundR = true
			}
		}
	}
	if !foundR {
		t.Fatalf("vip should have at least one route through R")
	}
}

// 方向约束：单向边反向通行必须被拒绝，双向边两个方向均可。
func TestDirectionFilter(t *testing.T) {
	g := testGraph(t)
	if _, rj := g.Check(g.Edges["e1"], "A", FilterRequest{Minute: 600}); rj == nil {
		t.Fatal("one-way edge e1 must reject reverse traversal")
	}
	if head, rj := g.Check(g.Edges["e3"], "B", FilterRequest{Minute: 600}); rj != nil || head != "A" {
		t.Fatalf("bidirect edge e3 should allow B->A, head=%q rj=%v", head, rj)
	}
}

// vip 继承普通通行权；guest 不能进入 vip 限定区。
func TestRoleInheritance(t *testing.T) {
	g := testGraph(t)
	g.Edges["e4"].Access = []string{"guest"}
	if _, rj := g.Check(g.Edges["e4"], "A", FilterRequest{Role: "vip", Minute: 600}); rj != nil {
		t.Fatalf("vip should inherit guest access: %v", rj)
	}
	if _, rj := g.Check(g.Edges["e12"], "R", FilterRequest{Role: "guest", Minute: 600}); rj == nil ||
		rj.Reason != ReasonAccess {
		t.Fatalf("guest must be rejected from vip edge e12: %+v", rj)
	}
}

// 跨午夜时段判断：22:00-06:00 在 23:00 开放、在 12:00 关闭。
func TestOvernightWindow(t *testing.T) {
	g := testGraph(t)
	g.Edges["e1"].WindowStart, g.Edges["e1"].WindowEnd = 1320, 360
	if !g.Edges["e1"].WindowOpen(1380) {
		t.Fatal("window should be open at 23:00")
	}
	if g.Edges["e1"].WindowOpen(720) {
		t.Fatal("window should be closed at 12:00")
	}
}
