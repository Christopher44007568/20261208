package negotiation

func cloneItems(items []ClipItem) []ClipItem {
	if items == nil {
		return nil
	}
	result := make([]ClipItem, len(items))
	copy(result, items)
	return result
}

func (r *Request) cloneLocked() *Request {
	clone := *r
	clone.Formats = append([]string(nil), r.Formats...)
	clone.Events = append([]Event(nil), r.Events...)
	clone.Items = cloneItems(r.Items)
	clone.mu = nil
	clone.cancel = nil
	if r.Result != nil {
		result := *r.Result
		result.Items = cloneItems(r.Result.Items)
		clone.Result = &result
	}
	if r.Failure != nil {
		failure := *r.Failure
		clone.Failure = &failure
	}
	return &clone
}

func (m *Manager) ProviderSnapshot() (ScenarioConfig, int, int, int) {
	provider, ok := m.provider.(*ScriptedProvider)
	if !ok {
		return ScenarioConfig{Mode: ScenarioOK}, 0, 0, 0
	}
	active, maxActive, total := provider.ConcurrencySnapshot()
	return provider.Scenario(), active, maxActive, total
}

func (m *Manager) SetScenario(config ScenarioConfig) {
	if provider, ok := m.provider.(*ScriptedProvider); ok {
		provider.SetScenario(config)
	}
}

func (m *Manager) Reset() {
	m.mu.Lock()
	for _, request := range m.requests {
		request.mu.Lock()
		if request.cancel != nil {
			request.cancel()
		}
		request.mu.Unlock()
	}
	m.requests = make(map[string]*Request)
	m.mu.Unlock()
	if provider, ok := m.provider.(*ScriptedProvider); ok {
		provider.Reset()
	}
}
