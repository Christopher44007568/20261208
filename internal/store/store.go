package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"cspreplay/internal/model"
)

// ErrPolicyUnchanged is returned when a policy edit produces the same
// canonical policy text as the current version.
var ErrPolicyUnchanged = errors.New("策略内容与当前版本完全一致，未生成新版本")

// Store is the mutex-guarded, optionally persisted application state.
type Store struct {
	mu   sync.RWMutex
	path string
	data *Data
}

// Open loads the store from path. If the file does not exist it seeds a fresh
// store from seedReports (the embedded sample fixture) and seedPolicyText.
// When path is empty the store is in-memory only.
func Open(path string, seedReports []byte, seedPolicyText string) (*Store, error) {
	s := &Store{path: path}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var d Data
			if err := json.Unmarshal(b, &d); err != nil {
				return nil, fmt.Errorf("读取状态文件 %s 失败: %w", path, err)
			}
			if d.SchemaVersion == 0 {
				d.SchemaVersion = 1
			}
			s.data = &d
			s.markInterruptedRuns()
			return s, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if err := s.seed(seedReports, seedPolicyText); err != nil {
		return nil, err
	}
	if path != "" {
		if err := s.persistLocked(); err != nil {
			// Persistence failure must not block local in-memory use.
			fmt.Fprintf(os.Stderr, "warning: 无法持久化状态到 %s: %v\n", path, err)
		}
	}
	return s, nil
}

func (s *Store) markInterruptedRuns() {
	for _, r := range s.data.Runs {
		if r.Status == "running" {
			r.Status = "failed"
			r.Error = "服务重启导致该回放运行中断"
			r.FinishedAt = nowRFC3339()
		}
	}
}

func (s *Store) seed(seedReports []byte, seedPolicyText string) error {
	parsed, err := model.ParsePayload(seedReports)
	if err != nil {
		return fmt.Errorf("解析内置样例事件失败: %w", err)
	}
	now := time.Now().UTC()
	d := &Data{
		SchemaVersion:    1,
		CapturedPolicies: map[string]string{},
		Batches:          []*model.ImportBatch{},
		Events:           []*model.Event{},
		Policies:         []*PolicyVersion{},
		Runs:             []*Run{},
		PolicySeq:        1,
		BatchSeq:         1,
		RunSeq:           0,
	}
	pv := &PolicyVersion{
		ID:        "policy-v1",
		Revision:  1,
		Text:      seedPolicyText,
		Hash:      model.PolicyHash(seedPolicyText),
		Note:      "内置基线策略",
		Source:    "seed",
		CreatedAt: now.Format(timestampLayout),
	}
	d.Policies = append(d.Policies, pv)
	d.CurrentPolicyID = pv.ID

	batch := &model.ImportBatch{
		ID:         "batch-seed",
		SourceName: "sample-csp-reports.json",
		Format:     parsed.Format,
		ImportedAt: now.Format(timestampLayout),
	}
	d.Batches = append(d.Batches, batch)

	seen := map[string]bool{}
	for _, rep := range parsed.Reports {
		ev := model.NewEvent(rep, batch.ID, batch.SourceName, now)
		if seen[ev.ID] {
			batch.Skipped++
			continue
		}
		seen[ev.ID] = true
		d.Events = append(d.Events, ev)
		batch.Added++
		s.rememberCapturedLocked(d, ev)
	}
	batch.Total = len(parsed.Reports)
	s.data = d
	return nil
}

func (s *Store) rememberCapturedLocked(d *Data, ev *model.Event) {
	if ev.OriginalPolicy == "" || ev.CapturedPolicyHash == "" {
		return
	}
	for _, pv := range d.Policies {
		if pv.Hash == ev.CapturedPolicyHash {
			ev.CapturedPolicyVer = pv.ID
			return
		}
	}
	if _, ok := d.CapturedPolicies[ev.CapturedPolicyHash]; !ok {
		d.CapturedPolicies[ev.CapturedPolicyHash] = ev.OriginalPolicy
	}
	if ev.CapturedPolicyVer == "" {
		ev.CapturedPolicyVer = "captured:" + ev.CapturedPolicyHash
	}
}

// Reset replaces all state with a fresh seed. It returns the seeded events so
// the caller can create the baseline replay run.
func (s *Store) Reset(seedReports []byte, seedPolicyText string) ([]*model.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.seed(seedReports, seedPolicyText); err != nil {
		return nil, err
	}
	if err := s.persistLocked(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: 重置后持久化失败: %v\n", err)
	}
	return append([]*model.Event(nil), s.data.Events...), nil
}

func (s *Store) persistLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func nowRFC3339() string { return time.Now().UTC().Format(timestampLayout) }

func newID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return prefix + "_" + hex.EncodeToString(b[:])
}

// NewID generates a random prefixed identifier.
func NewID(prefix string) string { return newID(prefix) }

// Snapshot returns a deep-ish copy of the data for read-only API responses.
func (s *Store) Snapshot() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, _ := json.Marshal(s.data)
	var d Data
	_ = json.Unmarshal(b, &d)
	return d
}

// Events returns all stored events in import order.
func (s *Store) Events() []*model.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Event, len(s.data.Events))
	copy(out, s.data.Events)
	return out
}

// Event returns one event by ID.
func (s *Store) Event(id string) (*model.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.data.Events {
		if e.ID == id {
			return e, true
		}
	}
	return nil, false
}

// CurrentPolicy returns the current policy version.
func (s *Store) CurrentPolicy() *PolicyVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Policies {
		if p.ID == s.data.CurrentPolicyID {
			return p
		}
	}
	return s.data.Policies[len(s.data.Policies)-1]
}

// PolicyVersion returns a policy version by ID.
func (s *Store) PolicyVersion(id string) (*PolicyVersion, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Policies {
		if p.ID == id {
			return p, true
		}
	}
	return nil, false
}

// Policies returns the immutable lineage oldest-first.
func (s *Store) Policies() []*PolicyVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*PolicyVersion, len(s.data.Policies))
	copy(out, s.data.Policies)
	return out
}

// Runs returns all finalized/recorded runs oldest-first (append-only).
func (s *Store) Runs() []*Run {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Run, len(s.data.Runs))
	copy(out, s.data.Runs)
	return out
}

// Run returns a recorded run by ID.
func (s *Store) Run(id string) (*Run, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.data.Runs {
		if r.ID == id {
			return r, true
		}
	}
	return nil, false
}

// CapturedPolicy returns an imported report's original policy text snapshot.
func (s *Store) CapturedPolicy(hash string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.data.CapturedPolicies[hash]
	return t, ok
}

// ImportReports stores parsed reports, deduplicating by stable event ID.
func (s *Store) ImportReports(reports []model.CSPReport, sourceName, format string) (*model.ImportBatch, []*model.Event, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	s.data.BatchSeq++
	batch := &model.ImportBatch{
		ID:         fmt.Sprintf("batch-%d", s.data.BatchSeq),
		SourceName: sourceName,
		Format:     format,
		ImportedAt: now.Format(timestampLayout),
		Total:      len(reports),
	}
	existing := map[string]bool{}
	for _, e := range s.data.Events {
		existing[e.ID] = true
	}
	var added []*model.Event
	for _, rep := range reports {
		ev := model.NewEvent(rep, batch.ID, sourceName, now)
		if existing[ev.ID] {
			batch.Skipped++
			continue
		}
		existing[ev.ID] = true
		s.data.Events = append(s.data.Events, ev)
		added = append(added, ev)
		batch.Added++
		s.rememberCapturedLocked(s.data, ev)
	}
	s.data.Batches = append(s.data.Batches, batch)
	if err := s.persistLocked(); err != nil {
		return batch, added, batch.Skipped, fmt.Errorf("导入已写入但持久化失败: %w", err)
	}
	return batch, added, batch.Skipped, nil
}

// AppendRun records a finalized run. Runs are immutable once appended.
func (s *Store) AppendRun(r *Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.RunSeq++
	r.Seq = s.data.RunSeq
	if r.ID == "" {
		r.ID = fmt.Sprintf("run-%d", r.Seq)
	}
	s.data.Runs = append(s.data.Runs, r)
	if err := s.persistLocked(); err != nil {
		return fmt.Errorf("回放记录已生成但持久化失败: %w", err)
	}
	return nil
}

// EventTimeline returns all verdicts ever produced for an event across runs,
// oldest run first. History is never overwritten.
func (s *Store) EventTimeline(eventID string) []TimelineEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []TimelineEntry
	for _, r := range s.data.Runs {
		for _, v := range r.Results {
			if v.EventID == eventID {
				out = append(out, TimelineEntry{
					RunID:          r.ID,
					RunSeq:         r.Seq,
					RunStatus:      r.Status,
					Trigger:        r.Trigger,
					CreatedAt:      r.CreatedAt,
					PolicyID:       v.PolicyID,
					PolicyRevision: v.PolicyRevision,
					Verdict:        *v,
				})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].RunSeq < out[j].RunSeq })
	return out
}

// TimelineEntry pairs a verdict with its run provenance.
type TimelineEntry struct {
	RunID          string  `json:"runId"`
	RunSeq         int     `json:"runSeq"`
	RunStatus      string  `json:"runStatus"`
	Trigger        string  `json:"trigger"`
	CreatedAt      string  `json:"createdAt"`
	PolicyID       string  `json:"policyId"`
	PolicyRevision int     `json:"policyRevision"`
	Verdict        Verdict `json:"verdict"`
}
