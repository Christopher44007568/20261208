// Package checkpoint implements guarded rollback of the local alias-conflict
// state to an earlier checkpoint.
//
// Before restoring an old version the rollbacker compares every later
// commit ("subsequent commits"). If preconditions are insufficient, or a
// concurrent two-sided change is detected, rollback is paused with a
// structured reason instead of silently overwriting data.
package checkpoint

import (
	"fmt"

	"termalias/store"
	"termalias/term"
)

// ReasonCode explains why a rollback was paused.
type ReasonCode string

const (
	ReasonCheckpointMissing  ReasonCode = "checkpoint_missing"
	ReasonNoSubsequentCommit ReasonCode = "no_subsequent_commit"
	ReasonConcurrentChange   ReasonCode = "concurrent_change"
	ReasonDivergentCommit    ReasonCode = "divergent_subsequent_commit"
)

// SuspendedError means rollback was paused, not failed.
type SuspendedError struct {
	Code   ReasonCode
	Reason string
}

func (e *SuspendedError) Error() string {
	return fmt.Sprintf("rollback suspended (%s): %s", e.Code, e.Reason)
}

// GroupDiff describes one conflict group that changed between a checkpoint
// and the current state.
type GroupDiff struct {
	GroupID        string           `json:"groupId"`
	FromStatus     term.GroupStatus `json:"fromStatus"`
	ToStatus       term.GroupStatus `json:"toStatus"`
	Added          bool             `json:"added,omitempty"`
	Removed        bool             `json:"removed,omitempty"`
	SurfaceAdded   []string         `json:"surfaceAdded,omitempty"`
	SurfaceRemoved []string         `json:"surfaceRemoved,omitempty"`
}

// Report is the comparison result required before any rollback.
type Report struct {
	TargetSeq        int         `json:"targetSeq"`
	CurrentVersion   int         `json:"currentVersion"`
	SubsequentCommit int         `json:"subsequentCommits"`
	Diffs            []GroupDiff `json:"diffs"`
}

// PendingChange models a concurrent modification from another side
// (e.g. a second worker). Concurrent is true when the other side changed a
// group that also differs in the current local state.
type PendingChange struct {
	GroupID string
	Side    string
	Summary string
}

// Rollbacker performs guarded rollbacks against a store.
type Rollbacker struct {
	st *store.Store
}

func New(st *store.Store) *Rollbacker { return &Rollbacker{st: st} }

// Compare builds the diff of all commits after the named checkpoint.
func (r *Rollbacker) Compare(ref string) (Report, error) {
	cp, err := stFind(r.st, ref)
	if err != nil {
		return Report{}, err
	}
	current, err := r.st.Load()
	if err != nil {
		return Report{}, err
	}

	report := Report{
		TargetSeq:        cp.Seq,
		CurrentVersion:   current.Version,
		SubsequentCommit: current.Version - cp.State.Version,
		Diffs:            diffGroups(cp.State, current),
	}
	return report, nil
}

// Rollback restores the checkpoint state. It refuses when:
//   - there is no subsequent commit to roll back;
//   - a concurrent pending change touches one of the diffed groups;
//   - later commits are divergent and force is not set.
func (r *Rollbacker) Rollback(ref string, pending []PendingChange, force bool) (store.State, Report, error) {
	report, err := r.Compare(ref)
	if err != nil {
		return store.State{}, report, err
	}
	if report.SubsequentCommit <= 0 {
		return store.State{}, report, &SuspendedError{
			Code:   ReasonNoSubsequentCommit,
			Reason: "current state already matches the target checkpoint; nothing to roll back",
		}
	}

	touched := map[string]struct{}{}
	for _, d := range report.Diffs {
		touched[d.GroupID] = struct{}{}
	}
	for _, pc := range pending {
		if _, ok := touched[pc.GroupID]; ok {
			return store.State{}, report, &SuspendedError{
				Code: ReasonConcurrentChange,
				Reason: fmt.Sprintf(
					"two-sided change on group %s: local state differs and %s reports %q; resolve before rollback",
					pc.GroupID, pc.Side, pc.Summary),
			}
		}
	}

	if len(report.Diffs) > 0 && !force {
		return store.State{}, report, &SuspendedError{
			Code: ReasonDivergentCommit,
			Reason: fmt.Sprintf(
				"%d group(s) changed in subsequent commits; compare the report and re-run with force=true to roll back anyway",
				len(report.Diffs)),
		}
	}

	cp, err := stFind(r.st, ref)
	if err != nil {
		return store.State{}, report, err
	}
	restored := cp.State
	restored.Version = report.CurrentVersion + 1
	return restored, report, nil
}

func stFind(st *store.Store, ref string) (*store.Checkpoint, error) {
	cp, err := st.FindCheckpoint(ref)
	if err != nil {
		return nil, &SuspendedError{Code: ReasonCheckpointMissing, Reason: err.Error()}
	}
	return cp, nil
}

func diffGroups(old, cur store.State) []GroupDiff {
	oldByID := map[string]term.ConflictGroup{}
	for _, g := range old.Groups {
		oldByID[g.ID] = g
	}
	curByID := map[string]term.ConflictGroup{}
	for _, g := range cur.Groups {
		curByID[g.ID] = g
	}

	ids := map[string]struct{}{}
	for id := range oldByID {
		ids[id] = struct{}{}
	}
	for id := range curByID {
		ids[id] = struct{}{}
	}

	var diffs []GroupDiff
	for id := range ids {
		o := oldByID[id]
		c := curByID[id]
		_, inOld := oldByID[id]
		_, inCur := curByID[id]
		if inOld && inCur && surfacesOf(o) == surfacesOf(c) && o.Status == c.Status && o.Canonical == c.Canonical {
			continue
		}
		added, removed := surfaceDelta(o, c)
		d := GroupDiff{
			GroupID:        id,
			FromStatus:     o.Status,
			ToStatus:       c.Status,
			SurfaceAdded:   added,
			SurfaceRemoved: removed,
		}
		if !inOld {
			d.Added = true
		}
		if !inCur {
			d.Removed = true
		}
		diffs = append(diffs, d)
	}
	return diffs
}

func surfacesOf(g term.ConflictGroup) string {
	out := ""
	for _, s := range g.Surfaces() {
		out += s + "|"
	}
	return out
}

func surfaceDelta(o, c term.ConflictGroup) (added, removed []string) {
	oldSet := map[string]struct{}{}
	for _, s := range o.Surfaces() {
		oldSet[s] = struct{}{}
	}
	curSet := map[string]struct{}{}
	for _, s := range c.Surfaces() {
		curSet[s] = struct{}{}
	}
	for s := range curSet {
		if _, ok := oldSet[s]; !ok {
			added = append(added, s)
		}
	}
	for s := range oldSet {
		if _, ok := curSet[s]; !ok {
			removed = append(removed, s)
		}
	}
	return added, removed
}
