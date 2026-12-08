package refgraph

import (
	"encoding/json"
	"sync"
)

// GraphRepository is the storage seam used by the structured reference graph
// updater. The production implementation is MemoryRepository; local tests
// supply interface stubs that match records by the same business number and
// return ReasonError with an explicit cause when lookup/commit fails.
type GraphRepository interface {
	// NodeByBizNo matches a node by its stable business number.
	NodeByBizNo(bizNo string) (Node, error)
	// Snapshot returns a deep-copied committed graph.
	Snapshot() GraphData
	// Replace atomically swaps in the next committed graph.
	Replace(next GraphData) error
}

// MemoryRepository is a concurrency-safe in-memory GraphRepository.
type MemoryRepository struct {
	mu   sync.RWMutex
	data GraphData
}

// NewMemoryRepository seeds the repository with the sample graph.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{data: NewSeedGraph()}
}

// NewMemoryRepositoryWith stores an explicit initial graph (used by tests).
func NewMemoryRepositoryWith(initial GraphData) *MemoryRepository {
	if initial.Health.ValidCount == 0 && len(initial.References) > 0 {
		initial.References = Classify(initial.Nodes, initial.References)
		initial.Health = BuildHealth(initial.References)
	}
	return &MemoryRepository{data: initial}
}

// NodeByBizNo implements GraphRepository, matching the same business number.
func (r *MemoryRepository) NodeByBizNo(bizNo string) (Node, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if n, ok := FindNode(r.data.Nodes, bizNo); ok {
		return n, nil
	}
	return Node{}, NewReason(ErrNotFound,
		"业务编号 %q 在章节、术语与附件数据中匹配不到记录", bizNo)
}

// Snapshot returns a deep copy so callers can never mutate committed state.
func (r *MemoryRepository) Snapshot() GraphData {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return CloneGraph(r.data)
}

// Replace commits a whole graph snapshot under the write lock.
func (r *MemoryRepository) Replace(next GraphData) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data = CloneGraph(next)
	return nil
}

// Reset restores the deterministic seed graph.
func (r *MemoryRepository) Reset() GraphData {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data = NewSeedGraph()
	return CloneGraph(r.data)
}

// CloneGraph returns a deep copy via JSON round-trip. The graph contains only
// JSON-safe value types and slices, so this is simple and safe.
func CloneGraph(in GraphData) GraphData {
	b, err := json.Marshal(in)
	if err != nil {
		// All fields are plain data; a marshal failure is a programming error.
		panic(err)
	}
	var out GraphData
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	if out.Health.CircularRefs == nil {
		out.Health.CircularRefs = []Reference{}
	}
	if out.Health.DanglingRefs == nil {
		out.Health.DanglingRefs = []Reference{}
	}
	return out
}
