package csp

// DirectiveChange describes the difference of one directive between two
// policy versions.
type DirectiveChange struct {
	Directive string   `json:"directive"`
	Kind      string   `json:"kind"` // added | removed | changed
	Old       []string `json:"old,omitempty"`
	New       []string `json:"new,omitempty"`
}

// Diff returns directive-level changes between two parsed policies.
// Order and duplicate source tokens do not matter.
func Diff(oldP, newP *Policy) []DirectiveChange {
	var changes []DirectiveChange
	seen := map[string]bool{}
	for _, name := range oldP.Order {
		seen[name] = true
		oldTok := oldP.Directives[name]
		newTok, ok := newP.Directives[name]
		switch {
		case !ok:
			changes = append(changes, DirectiveChange{Directive: name, Kind: "removed", Old: oldTok})
		case !SameSources(oldTok, newTok):
			changes = append(changes, DirectiveChange{Directive: name, Kind: "changed", Old: oldTok, New: newTok})
		}
	}
	for _, name := range newP.Order {
		if seen[name] {
			continue
		}
		changes = append(changes, DirectiveChange{Directive: name, Kind: "added", New: newP.Directives[name]})
	}
	return changes
}

// ChangedDirectiveNames returns the names of changed directives.
func ChangedDirectiveNames(changes []DirectiveChange) []string {
	out := make([]string, 0, len(changes))
	for _, c := range changes {
		out = append(out, c.Directive)
	}
	return out
}

// AffectedDirectiveKeys returns the governing directive keys touched by the
// change set when resolving events under either policy version.
func AffectedDirectiveKeys(oldP, newP *Policy, changes []DirectiveChange) map[string]bool {
	keys := map[string]bool{}
	for _, c := range changes {
		keys[c.Directive] = true
	}
	// A change to default-src or to a concrete directive can move the
	// governing key for fallback directives (frame-src/worker-src/child-src).
	// The replay engine checks GoverningDirective under both policies, so no
	// extra expansion is needed here; this helper is kept for UI summaries.
	_ = oldP
	_ = newP
	return keys
}
