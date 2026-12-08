package store

import "testing"

func TestDraftIsNotSyncedAndBumpsVersion(t *testing.T) {
	s := New()

	entry, replay := s.UpsertDraft("doc-1", "hello")
	if replay {
		t.Fatal("first draft must not be a replay")
	}
	if entry.Synced {
		t.Fatal("a saved draft must not report as synced")
	}
	if entry.Version != 1 {
		t.Fatalf("expected version 1, got %d", entry.Version)
	}
}

func TestSyncMarksSyncedAndVersionsEachStateChange(t *testing.T) {
	s := New()

	draft, _ := s.UpsertDraft("doc-1", "hello")
	synced, replay := s.Sync("doc-1", "hello")

	if replay {
		t.Fatal("first sync of new content is not a replay")
	}
	if !synced.Synced {
		t.Fatal("sync must flip synced to true")
	}
	if synced.Version != draft.Version+1 {
		t.Fatalf("sync must advance version: draft=%d synced=%d", draft.Version, synced.Version)
	}

	replayEntry, replay := s.Sync("doc-1", "hello")
	if !replay {
		t.Fatal("re-syncing identical content must be an idempotent replay")
	}
	if replayEntry.Version != synced.Version {
		t.Fatal("idempotent replay must not advance the version")
	}
}

func TestDraftAfterSyncIsDesyncedAgain(t *testing.T) {
	s := New()

	s.Sync("doc-1", "hello")
	entry, _ := s.UpsertDraft("doc-1", "hello world")

	if entry.Synced {
		t.Fatal("a fresh local draft must not inherit the prior synced state")
	}
}

func TestAppendWriteRecordsFormatAndSource(t *testing.T) {
	s := New()

	entry := s.AppendWrite("doc-1", WriteRecord{Format: "text/plain", Source: "clipboard-api"})
	if len(entry.WriteLog) != 1 {
		t.Fatalf("expected one write record, got %d", len(entry.WriteLog))
	}
	if entry.WriteLog[0].Format != "text/plain" || entry.WriteLog[0].Source != "clipboard-api" {
		t.Fatalf("unexpected record: %+v", entry.WriteLog[0])
	}

	entry = s.AppendWrite("doc-1", WriteRecord{Format: "text/html", Source: "exec-command"})
	if len(entry.WriteLog) != 2 {
		t.Fatalf("expected two write records, got %d", len(entry.WriteLog))
	}
}

func TestAtVersionReturnsCheckpointEntries(t *testing.T) {
	s := New()

	first, _ := s.UpsertDraft("doc-1", "a")
	s.UpsertDraft("doc-2", "b")

	at := s.AtVersion(first.Version)
	if len(at) != 1 || at[0].Draft != "a" || at[0].Synced {
		t.Fatalf("v1 checkpoint should contain only doc-1 draft, got %+v", at)
	}

	later := s.AtVersion(2)
	if len(later) != 2 {
		t.Fatalf("v2 checkpoint should contain both entries, got %+v", later)
	}
}
