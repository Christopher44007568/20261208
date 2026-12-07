package graph

// Sample 构造演示用约束路网：
// 包含单双向边、零容量路段、时段限行、VIP 访问限制区，
// 以及起终点之间多条可比较的候选路线。
func Sample() (*Graph, error) {
	nodes := []Node{
		{ID: "WH", Name: "仓库", X: 60, Y: 280},
		{ID: "A", Name: "分拣中心A", X: 200, Y: 140},
		{ID: "B", Name: "分拣中心B", X: 200, Y: 420},
		{ID: "C", Name: "城区枢纽", X: 380, Y: 280},
		{ID: "F", Name: "转运点F", X: 380, Y: 470},
		{ID: "D", Name: "北区站", X: 560, Y: 120},
		{ID: "E", Name: "南区站", X: 560, Y: 440},
		{ID: "M", Name: "市场", X: 740, Y: 100},
		{ID: "R", Name: "限制区", X: 740, Y: 280, Access: []string{"vip"}},
		{ID: "G", Name: "目的地G", X: 890, Y: 280},
	}
	edges := []Edge{
		{ID: "e1", From: "WH", To: "A", Direction: OneWay, Weight: 8, Capacity: 10},
		{ID: "e2", From: "WH", To: "B", Direction: OneWay, Weight: 6, Capacity: 10},
		{ID: "e3", From: "A", To: "B", Direction: BiDirect, Weight: 5, Capacity: 8},
		{ID: "e4", From: "A", To: "C", Direction: OneWay, Weight: 7, Capacity: 10},
		{ID: "e5", From: "B", To: "C", Direction: OneWay, Weight: 9, Capacity: 0},
		{ID: "e6", From: "C", To: "D", Direction: OneWay, Weight: 5, Capacity: 10,
			WindowStart: 480, WindowEnd: 720},
		{ID: "e7", From: "C", To: "E", Direction: OneWay, Weight: 6, Capacity: 10,
			WindowStart: 720, WindowEnd: 1080},
		{ID: "e8", From: "C", To: "F", Direction: BiDirect, Weight: 4, Capacity: 6},
		{ID: "e9", From: "D", To: "M", Direction: OneWay, Weight: 6, Capacity: 8},
		{ID: "e10", From: "E", To: "R", Direction: OneWay, Weight: 7, Capacity: 10},
		{ID: "e11", From: "M", To: "G", Direction: OneWay, Weight: 5, Capacity: 8},
		{ID: "e12", From: "R", To: "G", Direction: OneWay, Weight: 4, Capacity: 5,
			Access: []string{"vip"}},
		{ID: "e13", From: "D", To: "R", Direction: OneWay, Weight: 8, Capacity: 6},
		{ID: "e14", From: "F", To: "E", Direction: OneWay, Weight: 5, Capacity: 10},
		{ID: "e15", From: "B", To: "F", Direction: OneWay, Weight: 7, Capacity: 10},
		{ID: "e16", From: "C", To: "R", Direction: OneWay, Weight: 10, Capacity: 10,
			WindowStart: 1080, WindowEnd: 1320},
		{ID: "e17", From: "E", To: "G", Direction: OneWay, Weight: 12, Capacity: 6},
	}
	return New(nodes, edges)
}
