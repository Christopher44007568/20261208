package review

import (
	"sort"
	"sync"
)

// dependencyGraph maps a field to the fields derived from it.
type dependencyGraph struct {
	derived map[string][]string
}

func newDependencyGraph() *dependencyGraph {
	return &dependencyGraph{derived: make(map[string][]string)}
}

// Derives declares that field `from` feeds the derived field `to`.
func (g *dependencyGraph) Derives(from, to string) {
	for _, existing := range g.derived[from] {
		if existing == to {
			return
		}
	}
	g.derived[from] = append(g.derived[from], to)
	sort.Strings(g.derived[from])
}

// Affected returns all fields transitively derived from `field`,
// in deterministic order.
func (g *dependencyGraph) Affected(field string) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(f string)
	walk = func(f string) {
		for _, next := range g.derived[f] {
			if seen[next] {
				continue
			}
			seen[next] = true
			out = append(out, next)
			walk(next)
		}
	}
	walk(field)
	sort.Strings(out)
	return out
}

func decisionKey(pk, field string) string { return pk + "\x00" + field }

// Store holds all reviewer state. mu serializes every mutation so a retried
// request and a concurrent edit can never interleave a half-applied change.
type Store struct {
	mu sync.Mutex

	sources map[string]Source
	deps    *dependencyGraph

	decisions map[string]*Decision // key: pk + "\x00" + field
	receipts  map[string]bool      // opID -> processed (idempotent retries)
	revision  uint64               // bumped on every mutation
	epoch     uint64               // bumped when a session is restored/replaced

	merged   map[string]Record // write-back target, updated transactionally
	mergeLog []string
}

// NewStore builds an empty reviewer store.
func NewStore() *Store {
	return &Store{
		sources:   make(map[string]Source),
		deps:      newDependencyGraph(),
		decisions: make(map[string]*Decision),
		receipts:  make(map[string]bool),
		merged:    make(map[string]Record),
	}
}

// AddSource registers (or replaces) a version source. Replacing a source
// bumps the revision so in-flight mutations based on older data fail.
func (s *Store) AddSource(src Source) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := Source{Name: src.Name, Records: make(map[string]Record, len(src.Records))}
	for pk, rec := range src.Records {
		copied.Records[pk] = cloneRecord(rec)
	}
	s.sources[src.Name] = copied
	s.revision++
}

// Derives declares a field dependency: `from` feeds derived field `to`.
func (s *Store) Derives(from, to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deps.Derives(from, to)
	s.revision++
}

// Revision returns the current mutation revision.
func (s *Store) Revision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision
}

// Epoch returns the current session epoch.
func (s *Store) Epoch() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.epoch
}
