package facet

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// SnapshotID is the fixed mock snapshot served by the local proxy. The mock is
// deterministic and immutable for the life of the process; the digest lets
// the explorer prove counts and rows came from the same snapshot.
const SnapshotID = "open-data-catalog-2026-12-08"

// DefaultSnapshot returns the single built-in mock catalog snapshot.
func DefaultSnapshot() *Snapshot {
	records := mockRecords()
	for i := range records {
		records[i].Rank = i
	}
	snap := &Snapshot{
		ID:      SnapshotID,
		Version: "mock-v1",
		BuiltAt: "2026-12-08T00:00:00+08:00",
		Note:    "公共数据开放目录模拟快照：含 6 个分面、26 条稳定身份记录与 2 个上游跳过项。",
		Facets:  mockFacets(),
		Records: records,
	}
	snap.Digest = ComputeDigest(snap)
	return snap
}

// ComputeDigest returns the SHA-256 digest of the canonical snapshot content
// (the digest field itself is excluded).
func ComputeDigest(snap *Snapshot) string {
	copySnap := *snap
	copySnap.Digest = ""
	raw, err := json.Marshal(copySnap)
	if err != nil {
		return "digest-error"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

// rec builds a record; Rank is assigned by DefaultSnapshot from slice order so
// the original order is always the stable rank order.
func rec(id, title string, source Source, values map[string][]string) Record {
	return Record{ID: id, Title: title, Source: source, Values: values}
}

// vals builds a facet-value map from alternating key and pipe-joined values.
func vals(pairs ...string) map[string][]string {
	out := map[string][]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i]] = splitValues(pairs[i+1])
	}
	return out
}

func splitValues(joined string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(joined); i++ {
		if i == len(joined) || joined[i] == '|' {
			out = append(out, joined[start:i])
			start = i + 1
		}
	}
	return out
}
