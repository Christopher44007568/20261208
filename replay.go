package main

import (
	"fmt"
	"time"
)

// ReplayResult summarizes a replay run over the task log.
type ReplayResult struct {
	TasksReplayed int `json:"tasksReplayed"`
	OpsApplied    int `json:"opsApplied"`
	Annotations   int `json:"annotations"`
}

// Replay rebuilds annotation state from scratch using only the task log.
// This is the audit path: the log is the source of truth, so a failed run
// can be retried and the whole history replayed to verify the outcome.
func (s *Store) Replay() ReplayResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	annotations := map[string]*Annotation{}
	live := map[string]bool{}
	for k, v := range s.LiveObjects {
		live[k] = v
	}
	res := ReplayResult{}
	for _, taskID := range s.TaskOrder {
		t := s.Tasks[taskID]
		if t == nil || t.Status == "failed" {
			continue
		}
		res.TasksReplayed++
		for _, op := range t.Ops {
			skip := false
			for _, fo := range t.FailedOps {
				if fo.Op.OpID == op.OpID {
					skip = true // never applied; excluded from replay
					break
				}
			}
			if skip {
				continue
			}
			switch op.Type {
			case "upsertAnnotation":
				if op.Annotation != nil {
					a := *op.Annotation
					a.Orphaned = !live[objectKey(a.TargetType, a.TargetID)]
					annotations[a.ID] = &a
					res.OpsApplied++
				}
			case "deleteObject":
				delete(live, objectKey(op.TargetType, op.TargetID))
				for _, a := range annotations {
					if a.TargetType == op.TargetType && a.TargetID == op.TargetID {
						a.Orphaned = true
					}
				}
				res.OpsApplied++
			case "restoreObject":
				live[objectKey(op.TargetType, op.TargetID)] = true
				for _, a := range annotations {
					if a.TargetType == op.TargetType && a.TargetID == op.TargetID {
						a.Orphaned = false
					}
				}
				res.OpsApplied++
			}
		}
	}
	s.Annotations = annotations
	s.LiveObjects = live
	res.Annotations = len(annotations)
	s.saveLocked()
	return res
}

// ImportReport describes what an import did, including ownership mismatches.
type ImportReport struct {
	Restored   int      `json:"restored"`
	Quarantined int     `json:"quarantined"`
	Skipped    int      `json:"skipped"`
	Details    []string `json:"details"`
}

// ImportPayload is old annotation data being imported or replayed in.
type ImportPayload struct {
	DatasetID   string       `json:"datasetId"` // current dataset (the expected owner)
	Annotations []Annotation `json:"annotations"`
}

// Import restores old annotation data. Before restoring any incomplete
// content, each record's original ownership (its stored datasetId) is
// checked against the current dataset; mismatches are quarantined, not
// restored.
func (s *Store) Import(p ImportPayload) ImportReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	rep := ImportReport{}
	for _, a := range p.Annotations {
		if a.TargetID == "" || a.TargetType == "" {
			rep.Skipped++
			rep.Details = append(rep.Details, fmt.Sprintf("skipped %s: missing target", a.ID))
			continue
		}
		if a.DatasetID == "" || a.DatasetID != p.DatasetID {
			// Ownership check failed: quarantine instead of restoring.
			s.Quarantine = append(s.Quarantine, a)
			rep.Quarantined++
			rep.Details = append(rep.Details,
				fmt.Sprintf("quarantined %s: owner %q != dataset %q", a.ID, a.DatasetID, p.DatasetID))
			continue
		}
		if a.ID == "" {
			a.ID = fmt.Sprintf("ann-%d", time.Now().UnixNano())
		}
		a.Orphaned = !s.LiveObjects[objectKey(a.TargetType, a.TargetID)]
		a.UpdatedAt = time.Now()
		stored := a
		s.Annotations[a.ID] = &stored
		rep.Restored++
	}
	s.saveLocked()
	return rep
}
