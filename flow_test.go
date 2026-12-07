package a11ysummary

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// Invariant independent-cancel: canceling one request must not affect the
// other in-flight request.
func TestIndependentCancellation(t *testing.T) {
	sim := NewSimulator()

	ctxA, cancelA := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	var errA, errB error
	var itemsB int

	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errA = sim.Fetch(ctxA, "v1", FetchOptions{})
	}()
	go func() {
		defer wg.Done()
		var p *Payload
		p, errB = sim.Fetch(context.Background(), "v3", FetchOptions{Limit: 600})
		if p != nil {
			itemsB = len(p.Items)
		}
	}()

	time.Sleep(5 * time.Millisecond)
	cancelA()
	wg.Wait()

	if errA == nil || errA.Error() != "simulator: request canceled independently: context canceled" {
		t.Errorf("canceled request error = %v", errA)
	}
	if errB != nil {
		t.Errorf("surviving request error = %v", errB)
	}
	if itemsB != 600 {
		t.Errorf("surviving request items = %d, want 600", itemsB)
	}
}

// Invariant wait-for-refill: the resolver blocks while dependencies are
// missing and only resolves after the refill notification.
func TestWaitForRefill(t *testing.T) {
	sim := NewSimulator()
	sim.DeleteGroupProfile("live", "g-east")

	resolver := NewResolver(sim)
	state := SelectionState{CurrentGroupID: "g-east", FocusItemID: "item-00401"}

	type outcome struct {
		res *Resolution
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := resolver.Resolve(context.Background(), "live", state)
		done <- outcome{res, err}
	}()

	// The resolver must be blocked before the refill: no early return.
	select {
	case o := <-done:
		t.Fatalf("resolver returned early before refill: %+v", o)
	case <-time.After(3*sim.fetchDelay + 40*time.Millisecond):
	}

	sim.RefillGroupProfile("live", "g-east")

	var o outcome
	select {
	case o = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("resolver did not resolve after refill")
	}
	if o.err != nil {
		t.Fatalf("resolve: %v", o.err)
	}
	res := o.res
	if !res.Waited {
		t.Error("expected waited=true")
	}
	if res.Summary.Status != StatusReady {
		t.Errorf("status = %q, want ready", res.Summary.Status)
	}
	if res.Summary.CurrentGroup.Label != "华东分组" {
		t.Errorf("current group label = %q, want 华东分组", res.Summary.CurrentGroup.Label)
	}
	want := "当前分组：华东分组，本组已选 0 项；跨 6 个分组共已选 0 项；无排除项。"
	if res.Summary.Announcement != want {
		t.Errorf("announcement = %q\nwant %q", res.Summary.Announcement, want)
	}
	if len(res.Events) != 6 {
		t.Errorf("events = %d, want 6: %+v", len(res.Events), res.Events)
	}
	kinds := []string{"fetch", "fetched", "waiting", "notified", "refetched", "resolved"}
	for i, k := range kinds {
		if i < len(res.Events) && res.Events[i].Kind != k {
			t.Errorf("event[%d].kind = %q, want %q", i, res.Events[i].Kind, k)
		}
	}
}

// While waiting, the intermediate summary must stay in the waiting state and
// must not fabricate a label for the deleted group.
func TestIntermediateWaitingSummary(t *testing.T) {
	sim := NewSimulator()
	sim.DeleteGroupProfile("live", "g-east")
	p, err := sim.Fetch(context.Background(), "live", FetchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s := MergeSummary(p, SelectionState{CurrentGroupID: "g-east"})
	if s.Status != StatusWaitingDependencies {
		t.Fatalf("status = %q", s.Status)
	}
	if s.CurrentGroup.Label != "" || !s.CurrentGroup.PendingDependencies {
		t.Errorf("current group = %+v", s.CurrentGroup)
	}
	if !strings.Contains(s.Announcement, "当前分组 g-east 的档案记录等待补齐") {
		t.Errorf("announcement = %q", s.Announcement)
	}
}
