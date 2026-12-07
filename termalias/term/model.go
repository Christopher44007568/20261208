package term

import (
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"
)

// Kind classifies why an alias surface form exists.
type Kind string

const (
	KindFull        Kind = "full" // canonical full term
	KindAbbrev      Kind = "abbreviation"
	KindCase        Kind = "case"
	KindTranslation Kind = "translation"
)

// Alias is one observed surface form of a concept inside one module/language.
type Alias struct {
	ConceptID string `json:"conceptId"`
	Module    string `json:"module"`
	Language  string `json:"language"`
	Surface   string `json:"surface"`
	Kind      Kind   `json:"kind"`
	// TextRefs are the texts (files/locations) where this alias is used.
	TextRefs []TextRef `json:"textRefs"`
}

// TextRef points at a piece of affected text, kept verbatim on merge/undo.
type TextRef struct {
	Location string `json:"location"`
	Excerpt  string `json:"excerpt"`
}

// Concept is the human-readable definition behind an ID. Two different
// ConceptID values that share a surface form in the same language are
// homonyms and must never be merged.
type Concept struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Definition  string `json:"definition"`
}

// GroupStatus tracks the lifecycle of a conflict group.
type GroupStatus string

const (
	StatusPending GroupStatus = "pending"
	StatusMerged  GroupStatus = "merged"
)

// ConflictGroup is one conflict bucket: one concept in one module/language
// with more than one distinct surface form.
type ConflictGroup struct {
	ID        string      `json:"id"`
	ConceptID string      `json:"conceptId"`
	Module    string      `json:"module"`
	Language  string      `json:"language"`
	Status    GroupStatus `json:"status"`
	// Surfaces maps surface form -> the original alias that introduced it.
	// Original mappings are never removed, not even after a merge is undone.
	Aliases []Alias `json:"aliases"`
	// Canonical is the chosen canonical surface after a merge.
	Canonical string `json:"canonical,omitempty"`
	MergeSeq  int    `json:"mergeSeq,omitempty"`
}

// GroupKey is the grouping identity described in the task: concept+module+language.
type GroupKey struct {
	ConceptID string
	Module    string
	Language  string
}

func (k GroupKey) String() string {
	return k.ConceptID + "|" + k.Module + "|" + k.Language
}

// GroupID derives a stable ID for a concept/module/language bucket.
func GroupID(conceptID, module, language string) string {
	sum := sha1.Sum([]byte(conceptID + "\x00" + module + "\x00" + language))
	return "g_" + hex.EncodeToString(sum[:8])
}

func (g *ConflictGroup) Key() GroupKey {
	return GroupKey{ConceptID: g.ConceptID, Module: g.Module, Language: g.Language}
}

// Surfaces returns the distinct surface forms in stable (sorted) order.
func (g *ConflictGroup) Surfaces() []string {
	seen := map[string]struct{}{}
	var out []string
	for _, a := range g.Aliases {
		if _, ok := seen[a.Surface]; ok {
			continue
		}
		seen[a.Surface] = struct{}{}
		out = append(out, a.Surface)
	}
	sort.Strings(out)
	return out
}

// AffectedTexts returns every text reference contributed by every original
// alias, de-duplicated by location+excerpt.
func (g *ConflictGroup) AffectedTexts() []TextRef {
	seen := map[string]struct{}{}
	var out []TextRef
	for _, a := range g.Aliases {
		for _, ref := range a.TextRefs {
			key := ref.Location + "\x00" + ref.Excerpt
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, ref)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Location != out[j].Location {
			return out[i].Location < out[j].Location
		}
		return out[i].Excerpt < out[j].Excerpt
	})
	return out
}

// SameSurface reports whether two surface forms are treated as identical
// (case-insensitive) for homonym detection.
func SameSurface(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
