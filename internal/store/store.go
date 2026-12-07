package store

import (
	"sync"

	"example.com/typoadapter/internal/config"
)

// Store is the concurrency-safe in-memory state of the local Go service.
type Store struct {
	mu     sync.RWMutex
	config config.ScriptsConfig
	health string
}

// Health states exposed through GET /api/health.
const (
	HealthOK   = "ok"
	HealthDown = "down"
)

// New seeds the store with the built-in defaults and a healthy state.
func New() *Store {
	return &Store{
		config: config.DefaultConfig(),
		health: HealthOK,
	}
}

// Config returns a deep copy of the current config.
func (s *Store) Config() config.ScriptsConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config.Clone()
}

// Script returns the config of one script.
func (s *Store) Script(script config.ScriptKey) (config.TypographyConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.config[script]
	return entry, ok
}

// ReplaceAll overwrites the full config. Callers must validate first.
func (s *Store) ReplaceAll(next config.ScriptsConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = next.Clone()
}

// ReplaceScript overwrites only the target script, leaving others untouched.
func (s *Store) ReplaceScript(script config.ScriptKey, next config.TypographyConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config[script] = next
}

// ResetScript restores one script to its built-in default.
func (s *Store) ResetScript(script config.ScriptKey) config.TypographyConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	def := config.DefaultConfig()[script]
	s.config[script] = def
	return def
}

// Health returns the current service health state.
func (s *Store) Health() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.health
}

// SetHealth switches the service health state.
func (s *Store) SetHealth(state string) bool {
	if state != HealthOK && state != HealthDown {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.health = state
	return true
}
