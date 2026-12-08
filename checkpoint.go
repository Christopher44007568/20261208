package dqrulebench

// RestoreResult describes a checkpoint restore and the identity fencing it
// performed.
type RestoreResult struct {
	CheckpointID    string   `json:"checkpointId"`
	Name            string   `json:"name"`
	Gen             int      `json:"gen"`
	InvalidatedRuns []string `json:"invalidatedRuns"`
	RestoredRules   int      `json:"restoredRules"`
	RestoredSamples int      `json:"restoredSamples"`
}

// CreateCheckpoint captures the current rules and samples and the fence
// generation.
func (b *Bench) CreateCheckpoint(name string) *Checkpoint {
	b.mu.Lock()
	defer b.mu.Unlock()
	if name == "" {
		name = "checkpoint-" + timestamp(b.now())
	}
	cp := &Checkpoint{
		ID:        b.newID("cp"),
		Name:      name,
		Gen:       b.gen,
		CreatedAt: timestamp(b.now()),
		Rules:     cloneRules(b.store.ListRules()),
		Samples:   cloneSamples(b.store.ListSamples()),
	}
	b.checkpoints[cp.ID] = cp
	b.checkpointOrder = append(b.checkpointOrder, cp.ID)
	return cp
}

// ListCheckpoints returns checkpoints in creation order.
func (b *Bench) ListCheckpoints() []Checkpoint {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Checkpoint, 0, len(b.checkpointOrder))
	for _, id := range b.checkpointOrder {
		out = append(out, *b.checkpoints[id])
	}
	return out
}

// RestoreCheckpoint rolls rules/samples back to the checkpoint and advances
// the identity fence: every existing run identity becomes stale, and the next
// rehearsal mints a fresh run at the new generation.
func (b *Bench) RestoreCheckpoint(id string) (*RestoreResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	cp, ok := b.checkpoints[id]
	if !ok {
		return nil, ErrNotFound
	}

	invalidatedRuns := []string{}
	for _, rid := range b.runOrder {
		run := b.runs[rid]
		if run.Status != RunStale {
			run.Status = RunStale
			run.FinishedAt = timestamp(b.now())
			invalidatedRuns = append(invalidatedRuns, rid)
		}
	}

	b.gen = maxInt(b.gen, cp.Gen) + 1
	if err := b.store.RestoreState(cp.Rules, cp.Samples); err != nil {
		return nil, err
	}
	// Cached cells belong to the pre-restore rule versions; force a full
	// recomputation on the next rehearsal. Evidence is append-only and kept.
	b.cache = map[string]Cell{}

	return &RestoreResult{
		CheckpointID:    cp.ID,
		Name:            cp.Name,
		Gen:             b.gen,
		InvalidatedRuns: invalidatedRuns,
		RestoredRules:   len(cp.Rules),
		RestoredSamples: len(cp.Samples),
	}, nil
}

// CurrentGen exposes the active fence generation.
func (b *Bench) CurrentGen() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.gen
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func cloneRules(in []Rule) []Rule {
	out := make([]Rule, 0, len(in))
	for _, r := range in {
		out = append(out, cloneRule(r))
	}
	return out
}
