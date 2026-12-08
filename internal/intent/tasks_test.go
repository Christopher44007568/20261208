package intent

import (
	"sync"
	"testing"
)

func TestTaskManagerOneTaskPerIntentUnderConcurrency(t *testing.T) {
	manager := NewTaskManager()
	reg := NewRegistry()
	snap := sampleSnapshot()
	intent, _ := reg.CreateOpen("ses-1", "link-1", "tok-1", "/mockapi/t/x", snap, "prepare")

	const goroutines = 32
	var wg sync.WaitGroup
	results := make([]*DownloadTask, goroutines)
	reused := make([]bool, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key := ""
			if i%3 == 0 {
				key = "idem-shared"
			} else {
				key = "idem-" + string(rune('a'+i%26)) + "-" + itoaTest(int64(i))
			}
			task, wasReused := manager.Start(intent, key)
			results[i] = task
			reused[i] = wasReused
		}(i)
	}
	wg.Wait()

	firstID := results[0].ID
	createdCount := 0
	for i, task := range results {
		if task.ID != firstID {
			t.Fatalf("goroutine %d got task %s, want shared %s", i, task.ID, firstID)
		}
		if !reused[i] {
			createdCount++
		}
	}
	if createdCount != 1 {
		t.Fatalf("exactly one Start must create the task, got %d creations", createdCount)
	}

	tasks := manager.ListSession("ses-1")
	if len(tasks) != 1 {
		t.Fatalf("task list must contain exactly one task, got %d", len(tasks))
	}
}

func TestTaskManagerIdempotencyKeyReuse(t *testing.T) {
	manager := NewTaskManager()
	reg := NewRegistry()
	snap := sampleSnapshot()
	intentA, _ := reg.CreateOpen("ses-1", "link-a", "tok-a", "/a", snap, "prepare")
	intentB, _ := reg.CreateOpen("ses-1", "link-b", "tok-b", "/b", snap, "prepare")

	taskA1, _ := manager.Start(intentA, "same-key")
	taskA2, reused := manager.Start(intentA, "same-key")
	if !reused || taskA1.ID != taskA2.ID {
		t.Fatal("same idempotency key must return the same task")
	}

	// The same key on a different intent still resolves to the original
	// task because the key is the client's retry token.
	taskB, reusedB := manager.Start(intentB, "same-key")
	if !reusedB || taskB.ID != taskA1.ID {
		t.Fatal("idempotency key must dedupe retries globally")
	}

	other, _ := manager.Start(intentB, "different-key")
	if other.ID == taskA1.ID {
		t.Fatal("different intent with different key must create its own task")
	}
}

func itoaTest(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
