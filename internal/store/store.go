// Package store is the concurrency-safe in-memory state of the mock sync API.
// All state is deterministic and resettable via Reset so verification scenarios
// can be repeated without external dependencies.
package store

import (
	"sync"
	"time"

	"bilingualsync/internal/model"
)

// Store keeps request provenance, sync runs, item records and checkpoints.
type Store struct {
	mu sync.Mutex

	requests    []model.RequestLog
	runs        []model.Run
	itemRecords []model.ItemRecord
	checkpoints map[string]model.Checkpoint // keyed by CID

	requestSeq int
	runSeq     int
	itemSeq    int
}

// New creates an empty store.
func New() *Store {
	return &Store{checkpoints: make(map[string]model.Checkpoint)}
}

// Now is the single clock used by the store (overridable in tests via SetClock
// is unnecessary; time.Now is fine because ordering comes from sequence numbers).
func Now() int64 { return time.Now().UnixMilli() }

// AddRequest appends a request-access log entry and returns it with its seq.
func (s *Store) AddRequest(entry model.RequestLog) model.RequestLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requestSeq++
	entry.Seq = s.requestSeq
	if entry.At == 0 {
		entry.At = Now()
	}
	s.requests = append(s.requests, entry)
	return entry
}

// Requests returns a copy of the request log in call order.
func (s *Store) Requests() []model.RequestLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.RequestLog, len(s.requests))
	copy(out, s.requests)
	return out
}

// BeginRun allocates the next run sequence and ID.
func (s *Store) BeginRun(req model.SyncRequest, total int) model.Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runSeq++
	run := model.Run{
		ID:         runID(s.runSeq),
		Seq:        s.runSeq,
		StartedAt:  Now(),
		Source:     req.Source,
		Mode:       req.Mode,
		Filter:     req.Filter,
		Label:      req.RunLabel,
		Total:      total,
		LineageOps: req.LineageOps,
		Items:      []model.ItemRecord{},
	}
	s.runs = append(s.runs, run)
	return run
}

// AppendItem records one per-concept result on its run and the global ledger.
// It returns the stored record with the global item sequence assigned.
func (s *Store) AppendItem(run model.Run, rec model.ItemRecord) model.ItemRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.itemSeq++
	rec.Seq = s.itemSeq
	rec.RunID = run.ID
	rec.RunSeq = run.Seq
	if rec.At == 0 {
		rec.At = Now()
	}
	s.itemRecords = append(s.itemRecords, rec)

	for i := range s.runs {
		if s.runs[i].ID == run.ID {
			s.runs[i].Items = append(s.runs[i].Items, rec)
			switch rec.Status {
			case model.StatusSuccess:
				s.runs[i].Success++
			case model.StatusFailed:
				s.runs[i].Failed++
			case model.StatusSkipped:
				s.runs[i].Skipped++
			}
			break
		}
	}
	return rec
}

// FinishRun stamps the run completion time.
func (s *Store) FinishRun(run model.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.runs {
		if s.runs[i].ID == run.ID {
			s.runs[i].FinishedAt = Now()
			return
		}
	}
}

// Runs returns all runs in execution order with their item records.
func (s *Store) Runs() []model.Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Run, len(s.runs))
	copy(out, s.runs)
	return out
}

// ItemRecords returns the global per-item ledger in append order.
func (s *Store) ItemRecords() []model.ItemRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.ItemRecord, len(s.itemRecords))
	copy(out, s.itemRecords)
	return out
}

// Checkpoint returns the completed-version checkpoint for a CID, if any.
func (s *Store) Checkpoint(cid string) (model.Checkpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp, ok := s.checkpoints[cid]
	return cp, ok
}

// Checkpoints returns all checkpoints sorted by CID for stable output.
func (s *Store) Checkpoints() []model.Checkpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.Checkpoint, 0, len(s.checkpoints))
	for _, cp := range s.checkpoints {
		out = append(out, cp)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1].CID > out[j].CID; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

// SaveCheckpoint upserts the completed content version of a CID.
func (s *Store) SaveCheckpoint(cp model.Checkpoint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing := s.checkpoints[cp.CID]
	cp.Attempts = existing.Attempts + 1
	if cp.At == 0 {
		cp.At = Now()
	}
	s.checkpoints[cp.CID] = cp
}

// PriorFailedAttempts counts non-skipped failed records for a CID+hash pair.
// This powers fail-once mock injection across repeated runs.
func (s *Store) PriorFailedAttempts(cid, hash string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, rec := range s.itemRecords {
		if rec.CID == cid && rec.ContentHash == hash && rec.Status == model.StatusFailed {
			n++
		}
	}
	return n
}

// Reset wipes all runtime sync state. The seed document itself is static and
// is re-served by the seed package.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
	s.runs = nil
	s.itemRecords = nil
	s.checkpoints = make(map[string]model.Checkpoint)
	s.requestSeq = 0
	s.runSeq = 0
	s.itemSeq = 0
}

func runID(seq int) string {
	return "run-" + itoa(seq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
