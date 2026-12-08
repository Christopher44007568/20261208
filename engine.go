package dqrulebench

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"sync"
	"time"
)

// Bench is the local rehearsal engine: it owns the result cache, append-only
// evidence, the pending confirmation queue, run identities and checkpoints.
type Bench struct {
	store *Store
	mu    sync.Mutex
	now   func() time.Time

	cache map[string]Cell

	runs        map[string]*Run
	runOrder    []string
	reviews     map[string]*ReviewItem
	reviewOrder []string
	evidence    []Evidence

	checkpoints     map[string]*Checkpoint
	checkpointOrder []string

	gen int
	seq uint64
}

// NewBench wraps a store. A nil store creates an in-memory store.
func NewBench(store *Store) *Bench {
	if store == nil {
		store, _ = OpenStore("")
	}
	return &Bench{
		store:       store,
		now:         time.Now,
		cache:       map[string]Cell{},
		runs:        map[string]*Run{},
		reviews:     map[string]*ReviewItem{},
		checkpoints: map[string]*Checkpoint{},
	}
}

// Store exposes the backing store (used by the HTTP layer for direct CRUD).
func (b *Bench) Store() *Store { return b.store }

func (b *Bench) newID(prefix string) string {
	b.seq++
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		n := big.NewInt(int64(b.seq))
		for i := range raw {
			raw[i] = byte(n.Int64() >> (uint(i) * 4))
		}
	}
	return fmt.Sprintf("%s-%d-%s", prefix, b.now().UnixMilli(), hex.EncodeToString(raw[:]))
}

func cellKey(ruleID, sampleID string) string { return ruleID + "\x00" + sampleID }

func timestamp(now time.Time) string { return now.Format("2006-01-02 15:04:05.000") }

// RehearseRequest starts a full rehearsal. A non-empty RunID is a task
// identity presented for re-execution and must belong to the current fence
// generation; stale identities are rejected with stale_task_identity.
type RehearseRequest struct {
	RunID string `json:"runId,omitempty"`
}

// RehearseResult is the outcome of a full rehearsal.
type RehearseResult struct {
	Run       *Run         `json:"run"`
	Cells     []Cell       `json:"cells"`
	Hits      int          `json:"hits"`
	Conflicts int          `json:"conflicts"`
	Errors    int          `json:"errors"`
	Pending   []ReviewItem `json:"pending"`
}

// Rehearse runs the complete rule x fixed-sample matrix in dependency order.
func (b *Bench) Rehearse(req RehearseRequest) (*RehearseResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if req.RunID != "" {
		run, ok := b.runs[req.RunID]
		if !ok || run.Gen != b.gen || run.Status == RunStale || run.Status == RunFailed {
			status := "unknown"
			if ok {
				status = run.Status
			}
			return nil, &APIError{
				Code:    CodeStaleTaskIdentity,
				HTTP:    409,
				Message: "任务身份已随检查点恢复过期，不能沿用旧 runId 再次演练",
				Details: map[string]any{
					"runId": req.RunID, "status": status,
					"currentGen": b.gen, "runGen": runGenOrZero(run),
				},
			}
		}
	}

	rules := b.store.ListRules()
	if cycle := NewGraph(rules).DetectCycle(); cycle != nil {
		return nil, &APIError{Code: CodeCycleBlocked, HTTP: 409,
			Message: "规则依赖存在环，循环依赖阻止演练",
			Details: map[string]any{"cycle": cycle}}
	}
	order, err := NewGraph(rules).TopoOrder()
	if err != nil {
		return nil, err
	}
	rulesByID := make(map[string]Rule, len(rules))
	for _, r := range rules {
		rulesByID[r.ID] = r
	}
	samples := b.store.ListSamples()
	sort.Slice(samples, func(i, j int) bool { return samples[i].ID < samples[j].ID })

	run := &Run{
		ID:        b.newID("run"),
		Gen:       b.gen,
		Status:    RunRunning,
		Full:      true,
		Rules:     append([]string(nil), order...),
		CreatedAt: timestamp(b.now()),
	}
	b.runs[run.ID] = run
	b.runOrder = append(b.runOrder, run.ID)

	cells := make([]Cell, 0, len(order)*len(samples))
	hits, conflicts, errs := 0, 0, 0
	pending := make([]ReviewItem, 0)

	for _, sm := range samples {
		upstream := map[string]Cell{}
		for _, ruleID := range order {
			rule := rulesByID[ruleID]
			cell := b.evaluate(rule, sm, upstream, run.ID)
			b.annotateExpectation(&cell, sm)
			b.cache[cellKey(rule.ID, sm.ID)] = cell
			upstream[rule.ID] = cell
			cells = append(cells, cell)
			if cell.Status == CellError {
				errs++
			}
			if cell.Hit && cell.Status == CellEvaluated {
				hits++
				ev := b.appendEvidenceLocked(run.ID, rule, sm, cell)
				item := b.appendReviewLocked(run.ID, ev, rule, sm, cell)
				pending = append(pending, *item)
			}
			if cell.Conflict {
				conflicts++
			}
		}
	}

	run.Status = RunDone
	run.Cells = len(cells)
	run.FinishedAt = timestamp(b.now())
	return &RehearseResult{Run: run, Cells: cells, Hits: hits, Conflicts: conflicts, Errors: errs, Pending: pending}, nil
}

func runGenOrZero(r *Run) int {
	if r == nil {
		return -1
	}
	return r.Gen
}

// evaluate produces a cell and fills identity fields.
func (b *Bench) evaluate(rule Rule, sm Sample, upstream map[string]Cell, runID string) Cell {
	cell := Cell{
		RuleID: rule.ID, RuleVersion: rule.Version,
		SampleID: sm.ID, ObjectID: sm.Object.ID,
	}
	if !rule.Enabled {
		cell.Status = CellDisabled
		cell.Detail = "规则已关闭，未参与演练"
		return cell
	}
	res := evalRule(rule, sm.Object, upstream)
	cell.Hit = res.Hit
	cell.Status = res.Status
	cell.Detail = res.Detail
	cell.Error = res.Error
	return cell
}

func (b *Bench) annotateExpectation(cell *Cell, sm Sample) {
	// Keep the expected values visible, but only adjudicate expectations when
	// the rule actually produced a verdict. Disabled / skipped cells are not
	// contradictions of an expectation.
	if cell.Status != CellEvaluated && cell.Status != CellError {
		if want, ok := sm.Expected[cell.RuleID]; ok {
			w := want
			cell.ExpectedHit = &w
		}
		if wantErr, ok := sm.ExpectedError[cell.RuleID]; ok {
			cell.ExpectedErr = wantErr
		}
		return
	}
	if want, ok := sm.Expected[cell.RuleID]; ok {
		w := want
		cell.ExpectedHit = &w
		if cell.Status == CellEvaluated {
			match := cell.Hit == want
			cell.Match = &match
			cell.Conflict = !match
		}
	}
	if wantErr, ok := sm.ExpectedError[cell.RuleID]; ok {
		cell.ExpectedErr = wantErr
		match := (cell.Status == CellError) == wantErr
		cell.Match = &match
		if !match {
			cell.Conflict = true
		}
	}
}

func (b *Bench) appendEvidenceLocked(runID string, rule Rule, sm Sample, cell Cell) Evidence {
	ev := Evidence{
		ID: b.newID("ev"), RunID: runID,
		RuleID: rule.ID, RuleVersion: rule.Version,
		SampleID: sm.ID, ObjectID: sm.Object.ID,
		RuleSnapshot: cloneRule(rule), Hit: cell.Hit, Detail: cell.Detail,
		CreatedAt: timestamp(b.now()),
	}
	b.evidence = append(b.evidence, ev)
	return ev
}

func (b *Bench) appendReviewLocked(runID string, ev Evidence, rule Rule, sm Sample, cell Cell) *ReviewItem {
	item := &ReviewItem{
		ID: b.newID("rv"), RunID: runID, EvidenceID: ev.ID,
		RuleID: rule.ID, RuleVersion: rule.Version,
		SampleID: sm.ID, ObjectID: sm.Object.ID, Hit: cell.Hit,
		Status: ReviewPending, CreatedAt: timestamp(b.now()),
	}
	b.reviews[item.ID] = item
	b.reviewOrder = append(b.reviewOrder, item.ID)
	return item
}

// EvidenceLog returns the append-only evidence, optionally filtered by rule.
func (b *Bench) EvidenceLog(ruleID string) []Evidence {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Evidence, 0, len(b.evidence))
	for _, ev := range b.evidence {
		if ruleID == "" || ev.RuleID == ruleID {
			out = append(out, ev)
		}
	}
	return out
}

// GetRun returns a run identity and its current status.
func (b *Bench) GetRun(id string) (Run, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	r, ok := b.runs[id]
	if !ok {
		return Run{}, false
	}
	return *r, true
}

// ListRuns returns runs in creation order.
func (b *Bench) ListRuns() []Run {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Run, 0, len(b.runOrder))
	for _, id := range b.runOrder {
		out = append(out, *b.runs[id])
	}
	return out
}

func cloneRule(r Rule) Rule {
	data, _ := json.Marshal(r)
	var c Rule
	_ = json.Unmarshal(data, &c)
	return c
}

func cloneSamples(in []Sample) []Sample {
	data, _ := json.Marshal(in)
	var out []Sample
	_ = json.Unmarshal(data, &out)
	return out
}
