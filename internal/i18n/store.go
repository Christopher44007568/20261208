package i18n

import (
	"sync"
	"time"
)

// Store holds the versioned catalog. Every mutation bumps the version and
// retains an immutable snapshot so any two versions can be compared.
type Store struct {
	mu        sync.RWMutex
	defaultLo string
	current   Snapshot
	history   []Snapshot
}

func NewStore(defaultLocale string, initial Catalog) *Store {
	seed := Snapshot{
		Version:   1,
		Catalog:   CloneCatalog(initial),
		Default:   defaultLocale,
		UpdatedAt: time.Now(),
		Note:      "初始资源包",
	}
	return &Store{
		defaultLo: defaultLocale,
		current:   seed,
		history:   []Snapshot{cloneSnapshot(seed)},
	}
}

func cloneSnapshot(s Snapshot) Snapshot {
	return Snapshot{
		Version:   s.Version,
		Catalog:   CloneCatalog(s.Catalog),
		Default:   s.Default,
		UpdatedAt: s.UpdatedAt,
		Note:      s.Note,
	}
}

func (s *Store) DefaultLocale() string {
	return s.defaultLo
}

func (s *Store) Current() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := cloneSnapshot(s.current)
	return cp
}

func (s *Store) Version() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current.Version
}

// History returns lightweight metadata for every retained version.
func (s *Store) History() []Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Snapshot, len(s.history))
	for i, snap := range s.history {
		out[i] = Snapshot{
			Version:   snap.Version,
			Default:   snap.Default,
			UpdatedAt: snap.UpdatedAt,
			Note:      snap.Note,
		}
	}
	return out
}

// snapshotAt returns an immutable copy of the given version.
func (s *Store) snapshotAt(version int) (Snapshot, bool) {
	for _, snap := range s.history {
		if snap.Version == version {
			return cloneSnapshot(snap), true
		}
	}
	return Snapshot{}, false
}

// Patch applies one cell mutation and recomputes only the affected keys.
// A nil value deletes the key (restoring prior candidates for that key);
// an empty string is stored as a defined-but-empty value.
func (s *Store) Patch(op PatchOp, requestedLocale string) PatchResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	affected := AffectedKeys(s.current.Catalog, s.defaultLo, requestedLocale, op.Locale, op.Key)

	bundle := s.current.Catalog[op.Locale]
	if bundle == nil {
		bundle = map[string]string{}
		s.current.Catalog[op.Locale] = bundle
	}

	deleted := false
	switch {
	case op.Value == nil:
		if _, ok := bundle[op.Key]; ok {
			delete(bundle, op.Key)
			deleted = true
		}
	case *op.Value == "":
		bundle[op.Key] = "" // defined but empty: retained, never valid fallback
	default:
		bundle[op.Key] = *op.Value
	}

	s.current.Version++
	s.current.UpdatedAt = time.Now()
	s.current.Note = noteFor(op, deleted)
	s.history = append(s.history, cloneSnapshot(s.current))

	return PatchResult{
		Version:      s.current.Version,
		AffectedKeys: affected,
		Deleted:      deleted,
		Note:         s.current.Note,
	}
}

func noteFor(op PatchOp, deleted bool) string {
	switch {
	case op.Value == nil && deleted:
		return "删除 " + op.Locale + " 的键 " + op.Key
	case op.Value == nil:
		return "尝试删除不存在的键 " + op.Locale + "/" + op.Key
	case *op.Value == "":
		return "将 " + op.Locale + "/" + op.Key + " 置为空字符串（已定义但非有效译文）"
	default:
		return "更新 " + op.Locale + "/" + op.Key
	}
}

// Diff compares two retained versions cell by cell.
func (s *Store) Diff(fromVersion, toVersion int) (VersionDiff, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	from, ok1 := s.snapshotAt(fromVersion)
	to, ok2 := s.snapshotAt(toVersion)
	if !ok1 || !ok2 {
		return VersionDiff{}, false
	}
	return VersionDiff{
		FromVersion: fromVersion,
		ToVersion:   toVersion,
		Changes:     diffCatalogs(from.Catalog, to.Catalog),
	}, true
}

func cellValue(cat Catalog, loc, key string) (*string, bool) {
	if bundle, ok := cat[loc]; ok {
		if val, defined := bundle[key]; defined {
			v := val
			return &v, true
		}
	}
	return nil, false
}

func diffCatalogs(from, to Catalog) []Change {
	locales := map[string]bool{}
	for loc := range from {
		locales[loc] = true
	}
	for loc := range to {
		locales[loc] = true
	}

	changes := []Change{}
	for loc := range locales {
		keys := map[string]bool{}
		for key := range from[loc] {
			keys[key] = true
		}
		for key := range to[loc] {
			keys[key] = true
		}
		for key := range keys {
			old, oldOK := cellValue(from, loc, key)
			new, newOK := cellValue(to, loc, key)
			if oldOK != newOK || (oldOK && newOK && *old != *new) {
				changes = append(changes, Change{
					Locale:   loc,
					Key:      key,
					OldValue: old,
					NewValue: new,
				})
			}
		}
	}
	sortChanges(changes)
	return changes
}
