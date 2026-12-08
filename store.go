package dqrulebench

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	rulesFileName      = "rules.json"
	samplesFileName    = "samples.json"
	storeFormatVersion = "1.0"
)

var ErrNotFound = newAPIError(CodeNotFound, 404, "资源不存在")

type rulesFile struct {
	Format string `json:"format"`
	Rules  []Rule `json:"rules"`
}

type samplesFile struct {
	Format  string   `json:"format"`
	Samples []Sample `json:"samples"`
}

// ImportResult reports what ImportSamples changed.
type ImportResult struct {
	Added            int      `json:"added"`
	Updated          int      `json:"updated"`
	PreservedRules   []string `json:"preservedRules"`
	PreservedExpects int      `json:"preservedExpectations"`
}

// Store persists rules and fixed samples in two separate JSON files so rule
// editing and sample editing never share a write path.
type Store struct {
	mu  sync.RWMutex
	dir string

	rulesPath   string
	samplesPath string

	rules   map[string]Rule
	samples map[string]Sample

	objects        map[string]DataObject
	deletedObjects map[string]bool
}

// OpenStore opens (or creates) the data directory and loads rules.json and
// samples.json independently. An empty dir means in-memory only.
func OpenStore(dir string) (*Store, error) {
	s := &Store{
		dir:            dir,
		rules:          map[string]Rule{},
		samples:        map[string]Sample{},
		objects:        map[string]DataObject{},
		deletedObjects: map[string]bool{},
	}
	if dir == "" {
		return s, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	s.rulesPath = filepath.Join(dir, rulesFileName)
	s.samplesPath = filepath.Join(dir, samplesFileName)
	if err := s.loadRules(); err != nil {
		return nil, err
	}
	if err := s.loadSamples(); err != nil {
		return nil, err
	}
	for _, sm := range s.samples {
		if !s.deletedObjects[sm.Object.ID] {
			s.objects[sm.Object.ID] = sm.Object
		}
	}
	return s, nil
}

func (s *Store) loadRules() error {
	data, err := os.ReadFile(s.rulesPath)
	if errors.Is(err, os.ErrNotExist) {
		return s.persistRulesLocked()
	}
	if err != nil {
		return fmt.Errorf("read rules.json: %w", err)
	}
	var f rulesFile
	if len(data) > 0 {
		if err := json.Unmarshal(data, &f); err != nil {
			return fmt.Errorf("parse rules.json: %w", err)
		}
	}
	for _, r := range f.Rules {
		s.rules[r.ID] = r
	}
	return nil
}

func (s *Store) loadSamples() error {
	data, err := os.ReadFile(s.samplesPath)
	if errors.Is(err, os.ErrNotExist) {
		return s.persistSamplesLocked()
	}
	if err != nil {
		return fmt.Errorf("read samples.json: %w", err)
	}
	var f samplesFile
	if len(data) > 0 {
		if err := json.Unmarshal(data, &f); err != nil {
			return fmt.Errorf("parse samples.json: %w", err)
		}
	}
	for _, sm := range f.Samples {
		s.samples[sm.ID] = sm
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) persistRulesLocked() error {
	if s.rulesPath == "" {
		return nil
	}
	rules := make([]Rule, 0, len(s.rules))
	for _, r := range s.rules {
		rules = append(rules, r)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return writeJSONAtomic(s.rulesPath, rulesFile{Format: storeFormatVersion, Rules: rules})
}

func (s *Store) persistSamplesLocked() error {
	if s.samplesPath == "" {
		return nil
	}
	samples := make([]Sample, 0, len(s.samples))
	for _, sm := range s.samples {
		samples = append(samples, sm)
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].ID < samples[j].ID })
	return writeJSONAtomic(s.samplesPath, samplesFile{Format: storeFormatVersion, Samples: samples})
}

// RulesFilePath / SamplesFilePath expose the separate persistence locations.
func (s *Store) RulesFilePath() string   { return s.rulesPath }
func (s *Store) SamplesFilePath() string { return s.samplesPath }

func (s *Store) ListRules() []Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Rule, 0, len(s.rules))
	for _, r := range s.rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Store) GetRule(id string) (Rule, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.rules[id]
	return r, ok
}

// CreateRule stores a new rule with version 1.
func (s *Store) CreateRule(r Rule) (Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.ID == "" {
		return Rule{}, newAPIError(CodeBadRequest, 400, "规则 id 不能为空")
	}
	if _, exists := s.rules[r.ID]; exists {
		return Rule{}, newAPIError(CodeConflict, 409, fmt.Sprintf("规则 %s 已存在", r.ID))
	}
	now := time.Now().Format(time.RFC3339)
	r.Version = 1
	r.CreatedAt = now
	r.UpdatedAt = now
	if r.Params == nil {
		r.Params = map[string]any{}
	}
	s.rules[r.ID] = r
	if err := s.persistRulesLocked(); err != nil {
		return Rule{}, err
	}
	return r, nil
}

// EditRule replaces a rule definition and bumps its version, preserving the
// rule identity. Old evidence references the previous version snapshot.
func (s *Store) EditRule(id string, next Rule) (Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.rules[id]
	if !ok {
		return Rule{}, ErrNotFound
	}
	next.ID = id
	next.Version = old.Version + 1
	next.CreatedAt = old.CreatedAt
	next.UpdatedAt = time.Now().Format(time.RFC3339)
	if next.Params == nil {
		next.Params = map[string]any{}
	}
	s.rules[id] = next
	if err := s.persistRulesLocked(); err != nil {
		return Rule{}, err
	}
	return next, nil
}

// SetRuleEnabled flips the runtime switch without changing the rule version.
func (s *Store) SetRuleEnabled(id string, enabled bool) (Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rules[id]
	if !ok {
		return Rule{}, ErrNotFound
	}
	r.Enabled = enabled
	s.rules[id] = r
	if err := s.persistRulesLocked(); err != nil {
		return Rule{}, err
	}
	return r, nil
}

func (s *Store) ListSamples() []Sample {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Sample, 0, len(s.samples))
	for _, sm := range s.samples {
		out = append(out, sm)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (s *Store) GetSample(id string) (Sample, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sm, ok := s.samples[id]
	return sm, ok
}

// AddSample creates a fixed sample. Expectations may be seeded explicitly.
func (s *Store) AddSample(sm Sample) (Sample, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sm.ID == "" {
		return Sample{}, newAPIError(CodeBadRequest, 400, "样例 id 不能为空")
	}
	if _, exists := s.samples[sm.ID]; exists {
		return Sample{}, newAPIError(CodeConflict, 409, fmt.Sprintf("样例 %s 已存在，请使用导入或更新接口", sm.ID))
	}
	if sm.Expected == nil {
		sm.Expected = map[string]bool{}
	}
	if sm.ExpectedError == nil {
		sm.ExpectedError = map[string]bool{}
	}
	if sm.CreatedAt == "" {
		sm.CreatedAt = time.Now().Format(time.RFC3339)
	}
	s.samples[sm.ID] = sm
	if !s.deletedObjects[sm.Object.ID] {
		s.objects[sm.Object.ID] = sm.Object
	}
	if err := s.persistSamplesLocked(); err != nil {
		return Sample{}, err
	}
	return sm, nil
}

// ImportSamples upserts sample objects. For samples that already exist, all
// existing expectations are preserved; only SetExpected can change them.
func (s *Store) ImportSamples(in []Sample) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := ImportResult{PreservedRules: []string{}}
	preservedSet := map[string]bool{}
	for _, incoming := range in {
		if incoming.ID == "" {
			return res, newAPIError(CodeBadRequest, 400, "导入样例缺少 id")
		}
		old, exists := s.samples[incoming.ID]
		if !exists {
			if incoming.Expected == nil {
				incoming.Expected = map[string]bool{}
			}
			if incoming.ExpectedError == nil {
				incoming.ExpectedError = map[string]bool{}
			}
			if incoming.CreatedAt == "" {
				incoming.CreatedAt = time.Now().Format(time.RFC3339)
			}
			s.samples[incoming.ID] = incoming
			res.Added++
		} else {
			// Preserve explicit expectations regardless of payload values.
			for ruleID := range incoming.Expected {
				if _, had := old.Expected[ruleID]; had {
					preservedSet[ruleID] = true
					res.PreservedExpects++
				}
			}
			for ruleID := range incoming.ExpectedError {
				if _, had := old.ExpectedError[ruleID]; had {
					preservedSet[ruleID] = true
				}
			}
			old.Name = incoming.Name
			old.Object = incoming.Object
			s.samples[incoming.ID] = old
			res.Updated++
		}
		if !s.deletedObjects[incoming.Object.ID] {
			s.objects[incoming.Object.ID] = incoming.Object
		}
	}
	for id := range preservedSet {
		res.PreservedRules = append(res.PreservedRules, id)
	}
	sort.Strings(res.PreservedRules)
	if err := s.persistSamplesLocked(); err != nil {
		return res, err
	}
	return res, nil
}

// SetExpected is the only supported mutation of a sample's expected hit.
func (s *Store) SetExpected(sampleID, ruleID string, want bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sm, ok := s.samples[sampleID]
	if !ok {
		return ErrNotFound
	}
	if sm.Expected == nil {
		sm.Expected = map[string]bool{}
	}
	sm.Expected[ruleID] = want
	s.samples[sampleID] = sm
	return s.persistSamplesLocked()
}

// SetExpectedError records that a rule evaluation is expected to error.
func (s *Store) SetExpectedError(sampleID, ruleID string, want bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sm, ok := s.samples[sampleID]
	if !ok {
		return ErrNotFound
	}
	if sm.ExpectedError == nil {
		sm.ExpectedError = map[string]bool{}
	}
	sm.ExpectedError[ruleID] = want
	s.samples[sampleID] = sm
	return s.persistSamplesLocked()
}

// ObjectExists reports whether the original object is still present.
func (s *Store) ObjectExists(objectID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.deletedObjects[objectID] {
		return false
	}
	_, ok := s.objects[objectID]
	return ok
}

// DeleteObject removes an original object and records a tombstone so later
// confirmations are rejected with source_object_deleted.
func (s *Store) DeleteObject(objectID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[objectID]; !ok && !s.deletedObjects[objectID] {
		return false
	}
	delete(s.objects, objectID)
	s.deletedObjects[objectID] = true
	return true
}

func (s *Store) ListObjects() []DataObject {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DataObject, 0, len(s.objects))
	for _, o := range s.objects {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// DataDir reports the backing directory ("" for memory-only stores).
func (s *Store) DataDir() string { return s.dir }

// RestoreState replaces rules and samples with a checkpoint snapshot and
// persists both files. Object registry/tombstones are rebuilt from samples.
func (s *Store) RestoreState(rules []Rule, samples []Sample) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.rules = make(map[string]Rule, len(rules))
	for _, r := range rules {
		s.rules[r.ID] = r
	}
	s.samples = make(map[string]Sample, len(samples))
	for _, sm := range samples {
		s.samples[sm.ID] = sm
	}
	s.objects = make(map[string]DataObject, len(samples))
	s.deletedObjects = map[string]bool{}
	for _, sm := range samples {
		s.objects[sm.Object.ID] = sm.Object
	}
	if err := s.persistRulesLocked(); err != nil {
		return err
	}
	return s.persistSamplesLocked()
}
