package cascade

import "sync"

// DiagnosticCache is a version-keyed cache of analysis reports.
type DiagnosticCache struct {
	mu      sync.Mutex
	entries map[string]*Report
	hits    int
	misses  int
}

func NewDiagnosticCache() *DiagnosticCache {
	return &DiagnosticCache{entries: map[string]*Report{}}
}

func (c *DiagnosticCache) Get(key string) (*Report, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.entries[key]
	if ok {
		c.hits++
		return r, true
	}
	c.misses++
	return nil, false
}

func (c *DiagnosticCache) Put(key string, r *Report) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = r
}

// Clear drops all cached diagnostics and resets hit counters.
func (c *DiagnosticCache) Clear() (entries, hits, misses int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entries = len(c.entries)
	hits = c.hits
	misses = c.misses
	c.entries = map[string]*Report{}
	c.hits = 0
	c.misses = 0
	return entries, hits, misses
}

func (c *DiagnosticCache) Stats() (entries, hits, misses int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries), c.hits, c.misses
}
