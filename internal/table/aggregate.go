package table

import (
	"sort"
	"strconv"
)

type aggKey struct{ record, col string }

// aggCache holds the last computed self/total per record/column. Partial
// recomputations overwrite only the affected entries.
type aggCache map[aggKey]Aggregate

func numericValue(r *Record, key string) (float64, bool) {
	v, ok := r.Values[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case jsonNumber:
		f, err := strconv.ParseFloat(string(n), 64)
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

type jsonNumber string

func selfValue(r *Record, c *Column) float64 {
	switch c.Aggregate {
	case "sum":
		f, _ := numericValue(r, c.Key)
		return f
	case "count":
		return 1
	default:
		return 0
	}
}

// recomputeAll rebuilds the cache from the full tree. It always walks every
// node, so rows hidden by a frontend filter still contribute to totals.
func recomputeAll(recs map[string]*Record, cols []*Column) aggCache {
	kids := childrenMap(recs)
	cache := aggCache{}
	var walk func(id string)
	walk = func(id string) {
		r := recs[id]
		for _, c := range cols {
			if c.Aggregate == "" {
				continue
			}
			total := selfValue(r, c)
			for _, ch := range kids[id] {
				walk(ch.ID)
				total += cache[aggKey{ch.ID, c.Key}].Total
			}
			cache[aggKey{id, c.Key}] = Aggregate{
				RecordID: id, Key: c.Key,
				Self: selfValue(r, c), Total: total,
			}
		}
	}
	for id := range recs {
		if recs[id].ParentID == "" {
			walk(id)
		}
	}
	return cache
}

// recomputeAffected recomputes only the given nodes plus, implicitly, their
// descendant subtrees during postorder traversal, and merges into cache.
// Callers pass the moved subtree and every old/new ancestor so unrelated
// branches are never recomputed.
func recomputeAffected(recs map[string]*Record, cols []*Column, cache aggCache, affected map[string]bool) {
	kids := childrenMap(recs)
	visiting := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		if visiting[id] {
			return
		}
		visiting[id] = true
		r, ok := recs[id]
		if !ok {
			return
		}
		for _, c := range cols {
			if c.Aggregate == "" {
				continue
			}
			total := selfValue(r, c)
			for _, ch := range kids[id] {
				walk(ch.ID)
				if got, ok := cache[aggKey{ch.ID, c.Key}]; ok {
					total += got.Total
				}
			}
			cache[aggKey{id, c.Key}] = Aggregate{
				RecordID: id, Key: c.Key,
				Self: selfValue(r, c), Total: total,
			}
		}
	}
	ids := mapsKeys(affected)
	sort.Strings(ids)
	for _, id := range ids {
		walk(id)
	}
}

func mapsKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (cache aggCache) list() []Aggregate {
	out := make([]Aggregate, 0, len(cache))
	for _, a := range cache {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RecordID != out[j].RecordID {
			return out[i].RecordID < out[j].RecordID
		}
		return out[i].Key < out[j].Key
	})
	return out
}
