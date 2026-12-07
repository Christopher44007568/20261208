package i18n

// CacheStats records how much work a recomputation actually did. A correct
// incremental edit leaves Recomputed far below Total and never bumps
// FullRefreshes.
type CacheStats struct {
	Total           int `json:"total"`
	Recomputed      int `json:"recomputed"`
	FullRefreshes   int `json:"fullRefreshes"`
	IncrementalRuns int `json:"incrementalRuns"`
}

// ExplainCache keeps explanations keyed by translation key for one requested
// locale. After a catalog mutation only the affected keys are recomputed;
// deleting a source object never triggers a full result refresh.
type ExplainCache struct {
	defaultLo       string
	requestedLocale string
	entries         map[string]Explanation
	stats           CacheStats
	initialized     bool
}

func NewExplainCache(defaultLocale, requestedLocale string) *ExplainCache {
	return &ExplainCache{
		defaultLo:       defaultLocale,
		requestedLocale: requestedLocale,
		entries:         map[string]Explanation{},
	}
}

// FullRefresh rebuilds every entry from scratch. Used only on first load.
func (c *ExplainCache) FullRefresh(cat Catalog) []Explanation {
	c.entries = map[string]Explanation{}
	for _, key := range AllKeys(cat) {
		c.entries[key] = Explain(cat, c.defaultLo, c.requestedLocale, key)
	}
	c.stats.Total = len(c.entries)
	c.stats.Recomputed = c.stats.Total
	c.stats.FullRefreshes++
	c.initialized = true
	return c.List()
}

func (c *ExplainCache) Initialized() bool {
	return c.initialized
}

// Recompute recalculates only the given keys, preserving every other entry.
// Missing keys (for example after a deletion) are pruned from the cache.
func (c *ExplainCache) Recompute(cat Catalog, keys []string) []Explanation {
	recomputed := 0
	known := map[string]bool{}
	for _, key := range AllKeys(cat) {
		known[key] = true
	}
	for _, key := range keys {
		if !known[key] {
			delete(c.entries, key)
			recomputed++
			continue
		}
		c.entries[key] = Explain(cat, c.defaultLo, c.requestedLocale, key)
		recomputed++
	}
	c.stats.Total = len(c.entries)
	c.stats.Recomputed = recomputed
	c.stats.IncrementalRuns++
	return c.List()
}

func (c *ExplainCache) Get(key string) (Explanation, bool) {
	exp, ok := c.entries[key]
	return exp, ok
}

func (c *ExplainCache) List() []Explanation {
	keys := make([]string, 0, len(c.entries))
	for key := range c.entries {
		keys = append(keys, key)
	}
	sortStrings(keys)
	out := make([]Explanation, 0, len(keys))
	for _, key := range keys {
		out = append(out, c.entries[key])
	}
	return out
}

func (c *ExplainCache) Stats() CacheStats {
	return c.stats
}
