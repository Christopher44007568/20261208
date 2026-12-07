package main

import "sync"

// Scenario is a switchable mock mode for local联调 of the renamer.
type Scenario struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

var scenarios = []Scenario{
	{ID: "success", Label: "全部成功", Description: "预览无冲突，应用全部写入成功"},
	{ID: "conflict", Label: "存在冲突键", Description: "新键已存在于语言文件，需要逐项确认"},
	{ID: "duplicate", Label: "重复目标键", Description: "多个旧键指向同一新键"},
	{ID: "missing", Label: "遗漏引用", Description: "语言文件或模板中缺少旧键"},
	{ID: "partial-failure", Label: "部分失败回滚", Description: "写入中途失败，验证不留下新旧键混用"},
}

// ScenarioManager holds the active scenario and serves deterministic responses.
type ScenarioManager struct {
	mu     sync.RWMutex
	active string
}

func NewScenarioManager() *ScenarioManager {
	return &ScenarioManager{active: "success"}
}

func (m *ScenarioManager) Active() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.active
}

func (m *ScenarioManager) Set(id string) bool {
	for _, s := range scenarios {
		if s.ID == id {
			m.mu.Lock()
			m.active = id
			m.mu.Unlock()
			return true
		}
	}
	return false
}

func (m *ScenarioManager) List() []Scenario {
	return scenarios
}

// mockPairs returns the same deterministic rename batch for every request,
// so local联调 always receives an identical test response per scenario.
func mockPairs(scenario string) []RenamePair {
	switch scenario {
	case "conflict":
		return []RenamePair{
			{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"},
			{OldKey: "checkout.cancel", NewKey: "cart.title"}, // 与现有键冲突
		}
	case "duplicate":
		return []RenamePair{
			{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"},
			{OldKey: "checkout.cancel", NewKey: "checkout.placeOrder"}, // 重复目标键
		}
	case "missing":
		return []RenamePair{
			{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"},
			{OldKey: "checkout.ghost", NewKey: "checkout.phantom"}, // 不存在的旧键
		}
	default:
		return []RenamePair{
			{OldKey: "checkout.submit", NewKey: "checkout.placeOrder"},
			{OldKey: "checkout.cancel", NewKey: "checkout.abort"},
		}
	}
}
