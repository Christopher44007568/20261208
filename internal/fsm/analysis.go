package fsm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"sync"
	"time"
)

// Op is one replayed edit operation. Replay lets a viewer reproduce a
// colleague's change stream against an older snapshot without recomputing
// analysis for parts that the ops never touch.
type Op struct {
	Type string      `json:"type"` // upsertState|deleteState|upsertTransition|...
	Path string      `json:"path"` // logical region: states/transitions/...
	Data interface{} `json:"data"`
}

// ReplayResult reports what the ops changed and which analysis regions were
// actually recomputed.
type ReplayResult struct {
	Project     *Project `json:"project"`
	AppliedOps  int      `json:"appliedOps"`
	ChangedKeys []string `json:"changedKeys"`
	SkippedKeys []string `json:"skippedKeys"`
	Analysis    Analysis `json:"analysis"`
}

// Analyzer keeps the previous project fingerprint and the last analysis so
// repeated runs only recompute regions whose inputs actually changed.
type Analyzer struct {
	mu              sync.RWMutex
	lastFingerprint string
	lastProject     *Project
	lastAnalysis    Analysis
	hasResult       bool
}

// NewAnalyzer creates an analyzer seeded with the given project.
func NewAnalyzer(p *Project) *Analyzer {
	a := &Analyzer{}
	a.Analyze(p, nil)
	return a
}

// Analyze diffs the incoming project against the previous one. regions is an
// optional explicit change set (used by import/replay); when nil the regions
// are derived structurally.
func (a *Analyzer) Analyze(p *Project, regions []string) Analysis {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.analyzeLocked(p, regions)
}

// Replay applies a stream of ops and only recomputes analysis for the logical
// regions those ops touched. Regions not present in any op are skipped.
func (a *Analyzer) Replay(p *Project, ops []Op) (*ReplayResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	project := cloneProject(p)
	touched := map[string]bool{}
	applied := 0
	for _, op := range ops {
		if err := applyOp(project, op); err != nil {
			return nil, err
		}
		applied++
		if op.Path != "" {
			touched[op.Path] = true
		}
	}

	allRegions := []string{"states", "transitions", "actions", "variables", "scenarios", "initialState"}
	skipped := make([]string, 0)
	for _, region := range allRegions {
		if !touched[region] {
			skipped = append(skipped, region)
		}
	}
	analysis := a.analyzeLocked(project, sortedKeys(touched))
	return &ReplayResult{
		Project:     project,
		AppliedOps:  applied,
		ChangedKeys: sortedKeys(touched),
		SkippedKeys: skipped,
		Analysis:    analysis,
	}, nil
}

// analyzeLocked runs analysis assuming the caller already holds a.mu.
func (a *Analyzer) analyzeLocked(p *Project, regions []string) Analysis {
	fp := fingerprint(p)
	if a.hasResult && fp == a.lastFingerprint {
		a.lastAnalysis.ChangedKeys = []string{}
		return a.lastAnalysis
	}

	changed := regions
	if changed == nil {
		changed = DiffProjects(a.lastProject, p)
	}
	changedSet := map[string]bool{}
	for _, key := range changed {
		changedSet[key] = true
	}

	analysis := Analysis{
		Issues:       Validate(p),
		Reachability: reachabilityFor(p, a.lastProject, a.lastAnalysis.Reachability, changedSet),
		ChangedKeys:  sortedKeys(changedSet),
		RecomputedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	analysis.Publishable = !analysis.Issues.HasErrors()

	a.lastFingerprint = fp
	a.lastProject = cloneProject(p)
	a.lastAnalysis = analysis
	a.hasResult = true
	return analysis
}

func reachabilityFor(p *Project, prev *Project, cached Reachability, changed map[string]bool) Reachability {
	if !changed["states"] && !changed["transitions"] && !changed["initialState"] {
		// The edge graph is unchanged, so cached reachability stays valid.
		return cached
	}
	return ComputeReachability(p)
}

// DiffProjects returns the logical regions that differ between two projects.
// A nil previous project means every region is new.
func DiffProjects(prev, next *Project) []string {
	changed := map[string]bool{}
	if prev == nil {
		for _, key := range []string{"states", "transitions", "actions", "variables", "scenarios", "initialState"} {
			changed[key] = true
		}
		return sortedKeys(changed)
	}
	if prev.InitialState != next.InitialState {
		changed["initialState"] = true
	}
	if fingerprintRegion(prev.States) != fingerprintRegion(next.States) {
		changed["states"] = true
	}
	if fingerprintRegion(prev.Transitions) != fingerprintRegion(next.Transitions) {
		changed["transitions"] = true
	}
	if fingerprintRegion(prev.Actions) != fingerprintRegion(next.Actions) {
		changed["actions"] = true
	}
	if fingerprintRegion(prev.Variables) != fingerprintRegion(next.Variables) {
		changed["variables"] = true
	}
	if fingerprintRegion(prev.Scenarios) != fingerprintRegion(next.Scenarios) {
		changed["scenarios"] = true
	}
	return sortedKeys(changed)
}

func fingerprint(p *Project) string {
	return fingerprintRegion(p)
}

func fingerprintRegion(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "err"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func cloneProject(p *Project) *Project {
	b, err := json.Marshal(p)
	if err != nil {
		return p
	}
	var clone Project
	if err := json.Unmarshal(b, &clone); err != nil {
		return p
	}
	return &clone
}
