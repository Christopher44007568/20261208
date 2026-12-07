package graph

// 过滤阶段的拒绝原因。容量与访问时段是两个相互独立的阶段，
// 分别产生 capacity / window 原因，保证“分别过滤”可观测、可验证。
const (
	ReasonDirection = "direction"
	ReasonClosed    = "closed"
	ReasonCapacity  = "capacity"
	ReasonWindow    = "window"
	ReasonAccess    = "access"
)

// FilterRequest 是一次通行检查的上下文。
type FilterRequest struct {
	// Minute 为出发时刻（分钟，0-1440），用于访问时段判断。
	Minute int `json:"minute"`
	// Role 为访问者角色，用于访问限制判断；空字符串表示匿名角色。
	Role string `json:"role"`
}

// Reject 记录一条边在某个过滤阶段被拒绝的诊断信息。
type Reject struct {
	EdgeID string `json:"edgeId"`
	FromID string `json:"fromId"`
	ToID   string `json:"toId"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// Check 按固定的五个阶段依次检查一条边从 fromID 出发是否可通行。
// 任一阶段失败立即返回该阶段的拒绝原因；全部通过返回目标节点。
func (g *Graph) Check(e *Edge, fromID string, req FilterRequest) (string, *Reject) {
	head, ok := g.EdgeHead(e, fromID)
	if !ok {
		return "", reject(e, fromID, "", ReasonDirection,
			"one-way edge cannot be traversed in this direction")
	}

	// 阶段 2：路线点关闭过滤。出发节点或目标节点关闭都会使该边不可通行，
	// 从而保证路径经过的每一个中间点都处于开放状态。
	if g.Nodes[fromID].Closed || g.Nodes[head].Closed {
		closed := head
		if g.Nodes[fromID].Closed {
			closed = fromID
		}
		return "", reject(e, fromID, head, ReasonClosed,
			"waypoint "+closed+" is closed")
	}

	// 阶段 3：容量过滤（独立于时段过滤）。
	if e.Capacity <= 0 {
		return "", reject(e, fromID, head, ReasonCapacity,
			"edge has no remaining capacity")
	}

	// 阶段 4：访问时段过滤（独立于容量过滤）。
	if !e.WindowOpen(req.Minute) {
		return "", reject(e, fromID, head, ReasonWindow,
			"outside the allowed access time window")
	}

	// 阶段 5：访问限制，边与目标节点的角色集合都必须放行。
	// 特权角色 vip 继承普通通行权：guest 名单不会阻挡 vip。
	if !roleAllowed(req.Role, e.Access) || !roleAllowed(req.Role, g.Nodes[head].Access) {
		return "", reject(e, fromID, head, ReasonAccess,
			"role is not permitted on this edge or waypoint")
	}

	return head, nil
}

// OriginClosed 检查起点本身是否关闭（关闭点不可作为路线端点）。
func (g *Graph) OriginClosed(nodeID string) *Reject {
	if g.Nodes[nodeID] != nil && g.Nodes[nodeID].Closed {
		return &Reject{
			FromID: nodeID,
			ToID:   nodeID,
			Reason: ReasonClosed,
			Detail: "origin waypoint is closed",
		}
	}
	return nil
}

func roleAllowed(role string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	if role == "vip" {
		return true
	}
	for _, r := range allowed {
		if r == role {
			return true
		}
	}
	return false
}

func reject(e *Edge, fromID, toID, reason, detail string) *Reject {
	return &Reject{
		EdgeID: e.ID,
		FromID: fromID,
		ToID:   toID,
		Reason: reason,
		Detail: detail,
	}
}
