package freeze

import "testing"

func sampleInput(source string) AddRecordInput {
	return AddRecordInput{
		Source: source,
		SkippedProps: []SkippedProp{
			{Component: "UserCard", Prop: "theme", Prev: "dark", Next: "light", Compare: "shallow-equal"},
		},
		SkippedContexts: []SkippedContext{
			{Component: "UserCard", Context: "ThemeContext", Reason: "selector-opt-out"},
		},
		CacheBoundaries: []CacheBoundary{
			{Component: "UserList", Kind: "memo", HitKey: "users:v1"},
		},
		Reasons: []Reason{
			{Kind: "cache-boundary", Detail: "UserList memo blocked theme update"},
		},
	}
}

func TestRecordsKeepCallOrder(t *testing.T) {
	s := NewStore()
	sess := s.CreateSession("scene-a")
	for _, src := range []string{"u1", "u2", "u3"} {
		if _, created, err := s.AddRecord(sess.ID, sampleInput(src)); err != nil || !created {
			t.Fatalf("AddRecord(%s) created=%v err=%v", src, created, err)
		}
	}
	recs, err := s.ListRecords(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("want 3 records, got %d", len(recs))
	}
	for i, want := range []string{"u1", "u2", "u3"} {
		if recs[i].Source != want || recs[i].Seq != i+1 {
			t.Fatalf("record %d: want source=%s seq=%d, got %+v", i, want, i+1, recs[i])
		}
	}
}

func TestSameSourceDeduplicatesWithinSession(t *testing.T) {
	s := NewStore()
	sess := s.CreateSession("scene-a")
	first, created, err := s.AddRecord(sess.ID, sampleInput("update-1"))
	if err != nil || !created {
		t.Fatalf("first add: created=%v err=%v", created, err)
	}
	// Page became visible again, probe re-reports the same source.
	second, created, err := s.AddRecord(sess.ID, sampleInput("update-1"))
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("same source must not create a second record")
	}
	if second.ID != first.ID {
		t.Fatalf("same source must map to one result: %s vs %s", second.ID, first.ID)
	}
	recs, _ := s.ListRecords(sess.ID)
	if len(recs) != 1 {
		t.Fatalf("want 1 record after dedup, got %d", len(recs))
	}
}

func TestSceneSwitchCreatesIsolatedSession(t *testing.T) {
	s := NewStore()
	a := s.CreateSession("scene-a")
	b := s.CreateSession("scene-b")
	if a.ID == b.ID {
		t.Fatal("scene switch must create a new session")
	}
	if _, _, err := s.AddRecord(a.ID, sampleInput("src")); err != nil {
		t.Fatal(err)
	}
	// Same source in a different session is a separate result.
	if _, created, err := s.AddRecord(b.ID, sampleInput("src")); err != nil || !created {
		t.Fatalf("cross-session dedup must not apply: created=%v err=%v", created, err)
	}
	if _, _, err := s.AddRecord("missing", sampleInput("x")); err != ErrSessionNotFound {
		t.Fatalf("want ErrSessionNotFound, got %v", err)
	}
}

func TestRecomputeStoresRenderComparison(t *testing.T) {
	s := NewStore()
	sess := s.CreateSession("scene-a")
	rec, _, _ := s.AddRecord(sess.ID, sampleInput("src"))
	cmp := RenderCompare{
		SubtreeRoot: "UserList",
		Before:      map[string]int{"UserList": 4, "UserCard": 12},
		After:       map[string]int{"UserList": 1, "UserCard": 3},
	}
	got, err := s.Recompute(sess.ID, rec.ID, cmp)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusRecomputed {
		t.Fatalf("want status %q, got %q", StatusRecomputed, got.Status)
	}
	if got.Compare == nil || got.Compare.After["UserCard"] != 3 {
		t.Fatalf("compare not stored: %+v", got.Compare)
	}
	if _, err := s.Recompute(sess.ID, "nope", cmp); err != ErrRecordNotFound {
		t.Fatalf("want ErrRecordNotFound, got %v", err)
	}
}

func TestFixKeepsOldReasonsInHistory(t *testing.T) {
	s := NewStore()
	sess := s.CreateSession("scene-a")
	rec, _, _ := s.AddRecord(sess.ID, sampleInput("src"))
	reasonID := rec.Reasons[0].ID
	got, err := s.FixReasons(sess.ID, rec.ID, []string{reasonID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusFixed {
		t.Fatalf("want status %q, got %q", StatusFixed, got.Status)
	}
	if !got.Reasons[0].Fixed || got.Reasons[0].FixedAt == nil {
		t.Fatalf("reason not marked fixed: %+v", got.Reasons[0])
	}
	if len(got.History) != 1 || got.History[0].Reason.ID != reasonID {
		t.Fatalf("old reason must stay in history: %+v", got.History)
	}
	// Fixing again must fail instead of duplicating history.
	if _, err := s.FixReasons(sess.ID, rec.ID, []string{reasonID}); err != ErrReasonNotFound {
		t.Fatalf("want ErrReasonNotFound on re-fix, got %v", err)
	}
	// History survives later reads.
	again, _ := s.GetRecord(sess.ID, rec.ID)
	if len(again.History) != 1 {
		t.Fatalf("history lost: %+v", again.History)
	}
}
