package langswitch

import (
	"time"
)

// ScenarioResult 记录一个边界场景的核对依据：
// 展示状态、保存状态与执行记录三方数据。
type ScenarioResult struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Displayed   string   `json:"displayed"` // 协调器当前展示语言
	Saved       string   `json:"saved"`     // 协调器已保存语言
	Actions     []string `json:"actions"`   // 执行记录（action:lang）
	Expect      string   `json:"expect"`
	Pass        bool     `json:"pass"`
}

func langOf(b *Bundle) string {
	if b == nil {
		return "(none)"
	}
	return b.Lang
}

func collect(c *Coordinator, name, desc, expect string) ScenarioResult {
	view := c.Snapshot()
	r := ScenarioResult{
		Name:        name,
		Description: desc,
		Displayed:   langOf(view.Bundle),
		Saved:       langOf(c.Saved()),
		Expect:      expect,
	}
	for _, e := range c.Events() {
		r.Actions = append(r.Actions, e.Action+":"+e.Lang)
	}
	r.Pass = r.Displayed == expect && r.Saved == expect
	return r
}

// RunBoundaryScenarios 运行全部边界场景，返回可核对的边界数据。
func RunBoundaryScenarios() []ScenarioResult {
	return []ScenarioResult{
		scenarioRapidSwitch(),
		scenarioLateArrival(),
		scenarioFailureRetain(),
		scenarioPartialReject(),
		scenarioSourceDeleted(),
	}
}

// 连续快速切换：只提交最后一次语言，未完成请求被取消。
func scenarioRapidSwitch() ScenarioResult {
	sim := NewSimulator()
	for _, l := range []string{"zh", "en", "ja", "fr"} {
		sim.Latency[l] = 40 * time.Millisecond
	}
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	c.Switch("main", "zh")
	c.Switch("main", "en")
	c.Switch("main", "ja")
	<-c.Switch("main", "fr")
	time.Sleep(80 * time.Millisecond) // 等被取消的请求全部落地
	return collect(c, "rapid-switch",
		"用户连续切换 zh→en→ja→fr，仅最后一次 fr 提交，前序请求取消",
		"fr")
}

// 旧模块迟到：不响应取消的慢速 en 被快速 ja 取代，迟到结果不得覆盖新资源。
func scenarioLateArrival() ScenarioResult {
	sim := NewSimulator()
	sim.Latency["en"] = 60 * time.Millisecond
	sim.Stubborn["en"] = true
	sim.Latency["ja"] = 5 * time.Millisecond
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	c.Switch("main", "en")
	<-c.Switch("main", "ja")
	time.Sleep(100 * time.Millisecond) // 等 en 的迟到结果到达
	return collect(c, "late-arrival",
		"旧模块 en 迟到交付，不得覆盖已提交的 ja",
		"ja")
}

// 加载失败：保留上一份完整语言。
func scenarioFailureRetain() ScenarioResult {
	sim := NewSimulator()
	sim.FailLangs["fr"] = true
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	<-c.Switch("main", "fr")
	return collect(c, "failure-retain",
		"fr 加载失败，展示与保存均保留上一份完整语言 zh",
		"zh")
}

// 残缺资源：缺少动态提示的包整体拒绝，标题与提示不混语言。
func scenarioPartialReject() ScenarioResult {
	sim := NewSimulator()
	sim.Partial["en"] = true
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	<-c.Switch("main", "en")
	return collect(c, "partial-reject",
		"en 资源缺 hint.saved，整包拒绝，标题与动态提示仍同为 zh",
		"zh")
}

// 源对象删除：在途请求的来源被删除后，展示、保存与执行结果吻合。
func scenarioSourceDeleted() ScenarioResult {
	sim := NewSimulator()
	sim.Latency["en"] = 50 * time.Millisecond
	sim.Stubborn["en"] = true
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	c.Switch("main", "en")
	time.Sleep(10 * time.Millisecond)
	c.DeleteSource("main") // 动画协调中途删除源对象
	time.Sleep(80 * time.Millisecond)
	return collect(c, "source-deleted",
		"en 在途时源对象被删除，迟到结果丢弃，展示/保存/执行记录一致保持 zh",
		"zh")
}
