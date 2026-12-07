package snapshot

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTripAndVersion(t *testing.T) {
	store := newTestStore(t)
	entities := []Entity{entity("a", map[string]any{"name": "Alpha"})}

	snap, version, err := store.Save("s1", entities)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if version == "" || version != Version(snap) {
		t.Fatalf("version mismatch: %q vs %q", version, Version(snap))
	}

	loaded, loadedVersion, err := store.Load("s1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loadedVersion != version || len(loaded.Entities) != 1 || loaded.Entities[0].ID != "a" {
		t.Fatalf("round trip mismatch: %+v", loaded)
	}

	metas, err := store.List()
	if err != nil || len(metas) != 1 || metas[0].Version != version || metas[0].Corrupt {
		t.Fatalf("list metadata wrong: %+v err=%v", metas, err)
	}
}

func TestCorruptSnapshotCannotBeRecovered(t *testing.T) {
	store := newTestStore(t)
	if _, _, err := store.Save("broken", []Entity{entity("a", nil)}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	corruptPath := filepath.Join(store.dir, "broken"+snapshotExt)
	if err := os.WriteFile(corruptPath, []byte("{not valid json"), 0o644); err != nil {
		t.Fatalf("corrupt file: %v", err)
	}

	if _, _, err := store.Load("broken"); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("expected ErrCorrupt, got %v", err)
	}

	metas, err := store.List()
	if err != nil {
		t.Fatalf("list should tolerate corrupt files: %v", err)
	}
	if len(metas) != 1 || !metas[0].Corrupt || metas[0].Name != "broken" {
		t.Fatalf("corrupt meta wrong: %+v", metas)
	}

	// The corrupt file must still be removable so the user can recover
	// operationally, even though its data is gone.
	if err := store.Delete("broken"); err != nil {
		t.Fatalf("delete corrupt snapshot: %v", err)
	}
	if _, _, err := store.Load("broken"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestMissingSnapshot(t *testing.T) {
	store := newTestStore(t)
	if _, _, err := store.Load("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := store.Delete("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on delete, got %v", err)
	}
}

func TestSaveRejectsEmptyName(t *testing.T) {
	store := newTestStore(t)
	if _, _, err := store.Save("   ", nil); err == nil {
		t.Fatal("expected error for empty snapshot name")
	}
}

func TestSaveRejectsUnsafeNames(t *testing.T) {
	store := newTestStore(t)
	for _, name := range []string{"..", "../escape", "a/b", "a\\b", string([]byte{0})} {
		if _, _, err := store.Save(name, nil); err == nil {
			t.Fatalf("expected rejection for unsafe name %q", name)
		}
	}

	// Ordinary names including unicode and punctuation remain allowed.
	for _, name := range []string{"snapshot-1", "my snapshot.v2", "快照_001"} {
		if _, _, err := store.Save(name, nil); err != nil {
			t.Fatalf("valid name %q rejected: %v", name, err)
		}
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store
}
