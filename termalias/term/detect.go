package term

import "sort"

// Homonym records two different concepts sharing a surface form in one
// language/module. Such pairs can never be auto-merged.
type Homonym struct {
	Module   string   `json:"module"`
	Language string   `json:"language"`
	Surface  string   `json:"surface"`
	Concepts []string `json:"concepts"`
}

// Detector builds conflict groups from observed aliases.
type Detector struct {
	concepts map[string]Concept
}

func NewDetector(concepts []Concept) *Detector {
	d := &Detector{concepts: map[string]Concept{}}
	for _, c := range concepts {
		d.concepts[c.ID] = c
	}
	return d
}

// Detect groups aliases by concept+module+language and emits one conflict
// group per bucket that contains at least two distinct surface forms.
// Groups always start (or re-enter) StatusPending.
func (d *Detector) Detect(aliases []Alias) ([]ConflictGroup, []Homonym) {
	buckets := map[GroupKey][]Alias{}
	for _, a := range aliases {
		k := GroupKey{ConceptID: a.ConceptID, Module: a.Module, Language: a.Language}
		buckets[k] = append(buckets[k], a)
	}

	var groups []ConflictGroup
	for k, list := range buckets {
		group := ConflictGroup{
			ID:        GroupID(k.ConceptID, k.Module, k.Language),
			ConceptID: k.ConceptID,
			Module:    k.Module,
			Language:  k.Language,
			Status:    StatusPending,
			Aliases:   append([]Alias(nil), list...),
		}
		if len(group.Surfaces()) > 1 {
			groups = append(groups, group)
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].ID < groups[j].ID })

	homonyms := detectHomonyms(aliases)
	return groups, homonyms
}

// detectHomonyms finds identical surface forms (case-insensitive) in the
// same language/module bound to different concept IDs.
func detectHomonyms(aliases []Alias) []Homonym {
	type cell struct {
		module, language, surface string
	}
	conceptByCell := map[cell]map[string]struct{}{}
	for _, a := range aliases {
		c := cell{a.Module, a.Language, lower(a.Surface)}
		if conceptByCell[c] == nil {
			conceptByCell[c] = map[string]struct{}{}
		}
		conceptByCell[c][a.ConceptID] = struct{}{}
	}

	var out []Homonym
	for c, ids := range conceptByCell {
		if len(ids) < 2 {
			continue
		}
		list := make([]string, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		sort.Strings(list)
		out = append(out, Homonym{
			Module:   c.module,
			Language: c.language,
			Surface:  c.surface,
			Concepts: list,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Module != out[j].Module {
			return out[i].Module < out[j].Module
		}
		if out[i].Surface != out[j].Surface {
			return out[i].Surface < out[j].Surface
		}
		return out[i].Language < out[j].Language
	})
	return out
}

func lower(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}

// Ingest folds newly observed aliases into existing groups. Any group that
// gains a new distinct surface is forced back to StatusPending ("new
// conflicts automatically enter pending"). Previously recorded aliases and
// text references are preserved.
func Ingest(existing []ConflictGroup, incoming []Alias) []ConflictGroup {
	byID := map[string]*ConflictGroup{}
	for i := range existing {
		byID[existing[i].ID] = &existing[i]
	}

	for _, a := range incoming {
		id := GroupID(a.ConceptID, a.Module, a.Language)
		g := byID[id]
		if g == nil {
			existing = append(existing, ConflictGroup{
				ID:        id,
				ConceptID: a.ConceptID,
				Module:    a.Module,
				Language:  a.Language,
				Status:    StatusPending,
				Aliases:   []Alias{a},
			})
			byID[id] = &existing[len(existing)-1]
			continue
		}
		newSurface := true
		for _, old := range g.Aliases {
			if old.Surface == a.Surface {
				newSurface = false
				break
			}
		}
		g.Aliases = append(g.Aliases, a)
		if newSurface && len(g.Surfaces()) > 1 {
			g.Status = StatusPending
			g.Canonical = ""
		}
	}

	sort.Slice(existing, func(i, j int) bool { return existing[i].ID < existing[j].ID })
	return existing
}
