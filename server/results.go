package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ResultStore persists apply/undo outcomes keyed by object+filter so the
// workbench can re-display saved results after scope changes.
type ResultStore struct {
	mu   sync.Mutex
	path string
	all  map[string][]SavedResult
}

func resultKey(object, filter string) string {
	return object + "\x00" + filter
}

func NewResultStore(path string) *ResultStore {
	rs := &ResultStore{path: path, all: map[string][]SavedResult{}}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &rs.all)
	}
	return rs
}

func (rs *ResultStore) Add(object, filter string, r SavedResult) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	r.Object = object
	r.Filter = filter
	r.SavedAt = time.Now().UTC().Format(time.RFC3339)
	k := resultKey(object, filter)
	rs.all[k] = append([]SavedResult{r}, rs.all[k]...)
	if len(rs.all[k]) > 20 {
		rs.all[k] = rs.all[k][:20]
	}
	_ = rs.saveLocked()
}

func (rs *ResultStore) List(object, filter string) []SavedResult {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	out := append([]SavedResult{}, rs.all[resultKey(object, filter)]...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].SavedAt > out[j].SavedAt })
	return out
}

func (rs *ResultStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(rs.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rs.all, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(rs.path, raw, 0o644)
}
