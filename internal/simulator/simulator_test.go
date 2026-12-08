package simulator

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Christopher44007568/20261208/internal/domain"
)

func testDataset(t *testing.T) *domain.Dataset {
	t.Helper()
	ds, err := domain.DefaultDataset()
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func TestQueuedCallsKeepOrderAndTiming(t *testing.T) {
	sim := New(testDataset(t), 8*time.Millisecond)
	defer sim.Close()

	const calls = 8
	var wg sync.WaitGroup
	results := make(chan *CompareResponse, calls)
	for i := 0; i < calls; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, err := sim.Compare(context.Background(), CompareRequest{
				Left: "v1", Right: "v2", ClientRequestID: "client-" + itoa(int64(i)),
			})
			if err != nil {
				t.Errorf("compare %d: %v", i, err)
				return
			}
			results <- resp
		}(i)
	}
	wg.Wait()
	close(results)

	seen := map[string]bool{}
	for resp := range results {
		if resp.Comparison == nil {
			t.Fatal("missing comparison")
		}
		if resp.Sim.ResponseTimeMs < resp.Sim.ProcessingMs {
			t.Fatalf("response time should include processing: %+v", resp.Sim)
		}
		if resp.Sim.ProcessingMs < 8 {
			t.Fatalf("expected simulated latency, got %+v", resp.Sim)
		}
		if seen[resp.Sim.RequestID] {
			t.Fatalf("duplicate request id %s", resp.Sim.RequestID)
		}
		seen[resp.Sim.RequestID] = true
	}

	log := sim.Log()
	if len(log) != calls {
		t.Fatalf("expected %d log entries, got %d", calls, len(log))
	}
	var lastCompleted time.Time
	for i, entry := range log {
		if entry.Sequence != int64(i+1) {
			t.Fatalf("log entry %d has sequence %d", i, entry.Sequence)
		}
		if entry.Status != "done" {
			t.Fatalf("entry %d status %s", i, entry.Status)
		}
		if entry.CompletedAt.Before(lastCompleted) {
			t.Fatalf("completion timestamps moved backwards at %d", i)
		}
		lastCompleted = entry.CompletedAt
	}
	if log[calls-1].QueueWaitMs <= log[0].QueueWaitMs {
		t.Fatalf("later queued call should wait longer: %d vs %d",
			log[0].QueueWaitMs, log[calls-1].QueueWaitMs)
	}
}

func TestErrorCallIsQueuedAndLogged(t *testing.T) {
	sim := New(testDataset(t), 2*time.Millisecond)
	defer sim.Close()
	_, err := sim.Compare(context.Background(), CompareRequest{Left: "v1", Right: "nope"})
	if err == nil {
		t.Fatal("expected error for unknown version")
	}
	log := sim.Log()
	if len(log) != 1 || log[0].Status != "error" || log[0].Error == "" {
		t.Fatalf("unexpected log %+v", log)
	}
}

func TestCloseRejectsSubsequentCalls(t *testing.T) {
	sim := New(testDataset(t), time.Millisecond)
	sim.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := sim.Compare(ctx, CompareRequest{Left: "v1", Right: "v2"}); err == nil {
		t.Fatal("expected closed simulator error")
	}
}
