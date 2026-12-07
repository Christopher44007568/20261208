package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *FileStore {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	s, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func sampleRecord(id, name, hash string) Record {
	now := time.Now().UTC()
	return Record{
		ID: id, OriginalName: name, ContentHash: hash, Size: 12,
		Status: StatusSanitized, CreatedAt: now, UpdatedAt: now,
	}
}

func TestCreateGetListAndNotFound(t *testing.T) {
	s := newTestStore(t)
	rec := sampleRecord("r1", "a.svg", "hash-1")
	if _, err := s.Create(rec); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("r1")
	if err != nil || got.ContentHash != "hash-1" || got.Status != StatusSanitized {
		t.Fatalf("unexpected get result: %+v err=%v", got, err)
	}
	if _, err := s.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v err=%v", list, err)
	}
	if _, err := s.Create(rec); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate create should conflict, got %v", err)
	}
}

func TestSameNameDifferentContentIsNewRecord(t *testing.T) {
	s := newTestStore(t)
	r1 := sampleRecord("id-1", "logo.svg", "hash-aaa")
	r2 := sampleRecord("id-2", "logo.svg", "hash-bbb")
	if _, err := s.Create(r1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(r2); err != nil {
		t.Fatalf("same name with different content hash must be allowed: %v", err)
	}
	list, _ := s.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 records, got %d", len(list))
	}
}

func TestStatusTransitions(t *testing.T) {
	s := newTestStore(t)
	rec := sampleRecord("r1", "a.svg", "h")
	if _, err := s.Create(rec); err != nil {
		t.Fatal(err)
	}

	// A rejected record cannot transition anywhere.
	rej := sampleRecord("r2", "b.svg", "h2")
	rej.Status = StatusRejected
	if _, err := s.Create(rej); err != nil {
		t.Fatal(err)
	}
	rej.Status = StatusConfirmed
	if _, err := s.Update(rej); !errors.Is(err, ErrConflict) {
		t.Fatalf("rejected -> confirmed should conflict, got %v", err)
	}

	// Pending confirmation can be confirmed or canceled.
	rec.Status = StatusConfirmed
	updated, err := s.Update(rec)
	if err != nil || updated.Status != StatusConfirmed {
		t.Fatalf("confirm failed: %v %v", updated, err)
	}
	rec.Status = StatusCanceled
	if _, err := s.Update(rec); err != nil {
		t.Fatalf("confirm -> cancel should be allowed: %v", err)
	}
	rec.Status = StatusConfirmed
	if _, err := s.Update(rec); err != nil {
		t.Fatalf("cancel -> confirm should be allowed: %v", err)
	}

	// Update of an unknown id is NotFound, not a generic fault.
	rec.ID = "ghost"
	if _, err := s.Update(rec); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRawFileIsReadOnly(t *testing.T) {
	s := newTestStore(t)
	path, err := s.WriteRaw("r1", []byte("<svg/>"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o444 {
		t.Fatalf("raw file perm = %o, want 0444", info.Mode().Perm())
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err == nil {
		t.Fatal("overwriting the read-only original must fail")
	}
}

func TestFaultyStoreReportsFaultNotNotFound(t *testing.T) {
	s := newTestStore(t)
	rec := sampleRecord("r1", "a.svg", "h")
	if _, err := s.Create(rec); err != nil {
		t.Fatal(err)
	}
	s.SetFaulty(true)
	for name, call := range map[string]func() error{
		"get":    func() error { _, err := s.Get("r1"); return err },
		"list":   func() error { _, err := s.List(); return err },
		"update": func() error { _, err := s.Update(rec); return err },
		"raw":    func() error { _, err := s.WriteRaw("r2", nil); return err },
		"clean":  func() error { _, err := s.WriteClean("r2", nil); return err },
	} {
		if err := call(); !errors.Is(err, ErrFault) {
			t.Errorf("%s: expected ErrFault, got %v", name, err)
		}
	}
}
