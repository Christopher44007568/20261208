package store

import "testing"

func TestConcurrentSavesAreIndependentAndReplayable(t *testing.T) {
	records := New()
	done := make(chan string, 32)
	for i := 0; i < 32; i++ {
		go func(i int) {
			body := []byte("response-body-")
			body = append(body, byte('A'+i%26))
			id := records.Save(string(rune('a'+i%26)), "batch", "label", body)
			done <- id
		}(i)
	}
	ids := map[string]bool{}
	for i := 0; i < 32; i++ {
		ids[<-done] = true
	}
	if records.Count() != 32 {
		t.Fatalf("want 32 records, got %d", records.Count())
	}
	if len(ids) != 32 {
		t.Fatalf("want 32 unique record ids, got %d", len(ids))
	}
	for id := range ids {
		rec, err := records.Get(id)
		if err != nil {
			t.Fatalf("replay %s: %v", id, err)
		}
		if rec.ID != id || len(rec.Body) == 0 {
			t.Fatalf("replayed record mismatch: %+v", rec)
		}
		rec.Body[0] = 'X'
		again, _ := records.Get(id)
		if again.Body[0] == 'X' {
			t.Fatal("stored record was mutated through a returned copy")
		}
	}
}
