package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 按场景独立持久化到本地 JSON，保证刷新页面后修复记录、建议与依据仍在。
type Store struct {
	mu        sync.Mutex
	dir       string
	scenarios map[string]*Scenario
	faults    map[string]*FaultConfig
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:       dir,
		scenarios: map[string]*Scenario{},
		faults:    map[string]*FaultConfig{},
	}
	for key := range SeedScenarios() {
		s.faults[key] = &FaultConfig{TimeoutFirstSuggestion: true}
		path := filepath.Join(dir, key+".json")
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			sc := SeedScenarios()[key]
			s.scenarios[key] = sc
			if err := s.persistLocked(key); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		var sc Scenario
		if err := json.Unmarshal(data, &sc); err != nil {
			return nil, err
		}
		s.scenarios[key] = &sc
	}
	return s, nil
}

func (s *Store) persistLocked(key string) error {
	sc := s.scenarios[key]
	sc.SavedAt = time.Now()
	data, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, key+".json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, key+".json"))
}

func (s *Store) Save(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.scenarios[key]; !ok {
		return errors.New("场景不存在: " + key)
	}
	return s.persistLocked(key)
}

// With 在锁内执行读写操作，操作完成后持久化（persist=false 用于只读）。
func (s *Store) With(key string, persist bool, fn func(sc *Scenario, fc *FaultConfig) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, ok := s.scenarios[key]
	if !ok {
		return errors.New("场景不存在: " + key)
	}
	if err := fn(sc, s.faults[key]); err != nil {
		return err
	}
	if persist {
		return s.persistLocked(key)
	}
	return nil
}

func (s *Store) ScenarioMeta() []map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	metas := make([]map[string]string, 0, len(s.scenarios))
	for key, sc := range s.scenarios {
		metas = append(metas, map[string]string{"key": key, "title": sc.Title})
	}
	return metas
}

func (s *Store) Reset(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seed := SeedScenarios()[key]
	if seed == nil {
		return errors.New("场景不存在: " + key)
	}
	s.scenarios[key] = seed
	s.faults[key] = &FaultConfig{TimeoutFirstSuggestion: true}
	return s.persistLocked(key)
}
