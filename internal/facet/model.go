// Package facet implements the faceted-result-explorer domain: an immutable
// snapshot of catalog records, include/exclude conditions, snapshot-consistent
// facet counts, and human-readable explanations for every unavailable or
// skipped option.
//
// The package is pure Go standard library and has no HTTP or storage
// dependencies so the same engine is exercised by unit tests and by the
// request proxy in internal/proxy.
package facet

import (
	"errors"
	"fmt"
)

// Mode is how a condition constrains a facet value.
type Mode string

const (
	// ModeInclude keeps records that carry the value (OR within one facet).
	ModeInclude Mode = "include"
	// ModeExclude removes records that carry the value.
	ModeExclude Mode = "exclude"
)

// ValidMode reports whether m is a supported condition mode.
func ValidMode(m Mode) bool {
	return m == ModeInclude || m == ModeExclude
}

// Condition is one selected facet value with an include/exclude mode.
// Conditions combine with AND across facets; values inside one facet combine
// with OR for includes and are all removed for excludes.
type Condition struct {
	FacetKey string `json:"facetKey"`
	Value    string `json:"value"`
	Mode     Mode   `json:"mode"`
}

// Key is the stable identity of a condition within a query.
func (c Condition) Key() string {
	return c.FacetKey + "|" + c.Value + "|" + string(c.Mode)
}

// Source describes the provenance of a facet option or record. It is always
// carried through to the render payload so "why and where from" is inspectable.
type Source struct {
	Name   string `json:"name"`
	Feed   string `json:"feed"`
	Detail string `json:"detail,omitempty"`
}

func (s Source) Label() string {
	if s.Detail != "" {
		return s.Name + "（" + s.Detail + "）"
	}
	return s.Name
}

// Option is one facet value definition inside a snapshot. Skipped options are
// declared by the upstream feed but were not indexed; they are never dropped
// from the explorer and always carry a reason and source.
type Option struct {
	Value      string `json:"value"`
	Label      string `json:"label"`
	Source     Source `json:"source"`
	Skipped    bool   `json:"skipped,omitempty"`
	SkipReason string `json:"skipReason,omitempty"`
}

// Facet is an ordered dimension with its canonical option order.
type Facet struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Options     []Option `json:"options"`
}

// Record is one stable catalog entry. Rank is its original position in the
// snapshot and is the tie-free ordering identity used by every result list.
type Record struct {
	ID     string              `json:"id"`
	Rank   int                 `json:"rank"`
	Title  string              `json:"title"`
	Source Source              `json:"source"`
	Values map[string][]string `json:"values"`
}

// Snapshot is the immutable data view that both result rows and facet counts
// are computed from. One Explore call never mixes two snapshots.
type Snapshot struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	BuiltAt string   `json:"builtAt"`
	Note    string   `json:"note"`
	Digest  string   `json:"digest"`
	Facets  []Facet  `json:"facets"`
	Records []Record `json:"records"`
}

// Domain errors. The proxy maps these to structured HTTP error bodies that
// always contain a Chinese reason the explorer can render directly.
var (
	ErrUnknownSnapshot      = errors.New("unknown snapshot")
	ErrUnknownFacet         = errors.New("unknown facet")
	ErrUnknownFacetValue    = errors.New("unknown facet value")
	ErrInvalidMode          = errors.New("invalid condition mode")
	ErrConflictingCondition = errors.New("facet value cannot be both included and excluded")
	ErrMalformedCondition   = errors.New("malformed condition")
)

// ConditionError annotates a validation failure with the offending condition
// and a user-facing reason.
type ConditionError struct {
	Code      string
	Reason    string
	Condition *Condition
	Err       error
}

func (e *ConditionError) Error() string { return e.Reason }
func (e *ConditionError) Unwrap() error { return e.Err }

func conditionError(code string, err error, reason string, c *Condition) *ConditionError {
	return &ConditionError{Code: code, Reason: reason, Condition: c, Err: err}
}

// ValidationError is returned for an unknown snapshot id.
type ValidationError struct {
	Code   string
	Reason string
	Err    error
}

func (e *ValidationError) Error() string { return e.Reason }
func (e *ValidationError) Unwrap() error { return e.Err }

func validationError(code string, err error, reason string) *ValidationError {
	return &ValidationError{Code: code, Reason: reason, Err: err}
}

// LabelLookup resolves facet/value display labels from a snapshot.
type LabelLookup struct {
	FacetLabel map[string]string
	ValueLabel map[string]map[string]string
	Option     map[string]map[string]Option
}

// NewLabelLookup indexes the snapshot facets.
func NewLabelLookup(snap *Snapshot) *LabelLookup {
	ll := &LabelLookup{
		FacetLabel: map[string]string{},
		ValueLabel: map[string]map[string]string{},
		Option:     map[string]map[string]Option{},
	}
	for _, f := range snap.Facets {
		ll.FacetLabel[f.Key] = f.Label
		ll.ValueLabel[f.Key] = map[string]string{}
		ll.Option[f.Key] = map[string]Option{}
		for _, o := range f.Options {
			ll.ValueLabel[f.Key][o.Value] = o.Label
			ll.Option[f.Key][o.Value] = o
		}
	}
	return ll
}

func (ll *LabelLookup) facetLabel(key string) string {
	if label, ok := ll.FacetLabel[key]; ok {
		return label
	}
	return key
}

func (ll *LabelLookup) valueLabel(facetKey, value string) string {
	if m, ok := ll.ValueLabel[facetKey]; ok {
		if label, ok := m[value]; ok {
			return label
		}
	}
	return value
}

func modeLabel(m Mode) string {
	if m == ModeExclude {
		return "排除"
	}
	return "包含"
}

// Quote returns a compact human description, used in reasons and chips.
func (c Condition) Describe(ll *LabelLookup) string {
	return fmt.Sprintf("%s %s「%s」", modeLabel(c.Mode), ll.facetLabel(c.FacetKey), ll.valueLabel(c.FacetKey, c.Value))
}
