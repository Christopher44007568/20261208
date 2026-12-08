package dqrulebench

import "sort"

// RecomputeReport describes the scoped recomputation triggered by switching a
// rule. Only the root rule and its transitive downstream dependents are
// rewritten; every unrelated cached cell is preserved.
type RecomputeReport struct {
	RunID              string   `json:"runId"`
	RootRuleID         string   `json:"rootRuleId"`
	Enabled            bool     `json:"enabled"`
	Affected           []string `json:"affected"`
	RecomputedCells    int      `json:"recomputedCells"`
	PreservedCells     int      `json:"preservedCells"`
	ChangedCells       int      `json:"changedCells"`
	EscalationConflict bool     `json:"escalationConflict"`
	UnrelatedKept      bool     `json:"unrelatedKept"`
	NewEvidence        []string `json:"newEvidence"`
}

// SetRuleEnabledAndRecompute flips a rule switch and recomputes exactly the
// affected closure (the rule itself plus all downstream dependents) across all
// fixed samples.
func (b *Bench) SetRuleEnabledAndRecompute(ruleID string, enabled bool) (*RecomputeReport, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.store.GetRule(ruleID); !ok {
		return nil, ErrNotFound
	}
	if _, err := b.store.SetRuleEnabled(ruleID, enabled); err != nil {
		return nil, err
	}

	rules := b.store.ListRules()
	graph := NewGraph(rules)
	closure := graph.DownstreamClosure(ruleID)
	closureSet := make(map[string]bool, len(closure))
	for _, id := range closure {
		closureSet[id] = true
	}
	rulesByID := make(map[string]Rule, len(rules))
	for _, r := range rules {
		rulesByID[r.ID] = r
	}
	samples := b.store.ListSamples()
	sort.Slice(samples, func(i, j int) bool { return samples[i].ID < samples[j].ID })

	// Snapshot every unrelated cached cell so preservation can be verified.
	unrelatedBefore := make(map[string]Cell)
	for key, cell := range b.cache {
		if !closureSet[cell.RuleID] {
			unrelatedBefore[key] = cell
		}
	}

	run := &Run{
		ID:        b.newID("run"),
		Gen:       b.gen,
		Status:    RunRunning,
		Full:      false,
		Rules:     append([]string(nil), closure...),
		CreatedAt: timestamp(b.now()),
	}
	b.runs[run.ID] = run
	b.runOrder = append(b.runOrder, run.ID)

	rep := &RecomputeReport{
		RunID:          run.ID,
		RootRuleID:     ruleID,
		Enabled:        enabled,
		Affected:       closure,
		PreservedCells: len(unrelatedBefore),
		NewEvidence:    []string{},
	}

	changed := 0
	downstreamChanged := 0
	for _, sm := range samples {
		// Seed dependency lookups from the existing cache; closure cells are
		// overwritten in topological order as we go.
		upstream := map[string]Cell{}
		for _, cell := range b.cache {
			if cell.SampleID == sm.ID {
				upstream[cell.RuleID] = cell
			}
		}
		for _, affectedID := range closure {
			rule := rulesByID[affectedID]
			key := cellKey(affectedID, sm.ID)
			old, existed := b.cache[key]
			cell := b.evaluate(rule, sm, upstream, run.ID)
			b.annotateExpectation(&cell, sm)

			if existed && (old.Hit != cell.Hit || old.Status != cell.Status || old.Detail != cell.Detail) {
				changed++
				if affectedID != ruleID {
					downstreamChanged++
				}
			}
			b.cache[key] = cell
			upstream[affectedID] = cell
			rep.RecomputedCells++
			if cell.Hit && cell.Status == CellEvaluated {
				ev := b.appendEvidenceLocked(run.ID, rule, sm, cell)
				b.appendReviewLocked(run.ID, ev, rule, sm, cell)
				rep.NewEvidence = append(rep.NewEvidence, ev.ID)
			}
		}
	}

	unrelatedKept := true
	for key, before := range unrelatedBefore {
		after, ok := b.cache[key]
		if !ok || after != before {
			unrelatedKept = false
			break
		}
	}

	rep.ChangedCells = changed
	rep.EscalationConflict = downstreamChanged > 0
	rep.UnrelatedKept = unrelatedKept

	run.Status = RunDone
	run.Cells = rep.RecomputedCells
	run.FinishedAt = timestamp(b.now())
	return rep, nil
}

// CachedCells returns the latest cache cells sorted by sample then rule id.
func (b *Bench) CachedCells() []Cell {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Cell, 0, len(b.cache))
	for _, c := range b.cache {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SampleID != out[j].SampleID {
			return out[i].SampleID < out[j].SampleID
		}
		return out[i].RuleID < out[j].RuleID
	})
	return out
}
