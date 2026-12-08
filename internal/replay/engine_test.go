package replay

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cspreplay/internal/csp"
	"cspreplay/internal/group"
	"cspreplay/internal/model"
	"cspreplay/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-csp-reports.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "store.json"), seed, store.SeedPolicyText)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return st
}

func runAll(t *testing.T, st *store.Store, eng *Engine, id string) *store.Run {
	t.Helper()
	run, err := eng.Execute(context.Background(), Request{
		Trigger:             "seed",
		Scope:               store.Scope{Kind: "all"},
		TestEndpointVersion: "test-endpoint-v3",
	}, id)
	if err != nil {
		t.Fatalf("execute all: %v", err)
	}
	if err := st.AppendRun(run); err != nil {
		t.Fatalf("append run: %v", err)
	}
	return run
}

func TestBaselineReplayUnderPolicyV1(t *testing.T) {
	st := newTestStore(t)
	eng := NewEngine(st)
	run := runAll(t, st, eng, "run-base")
	if run.Status != "completed" || len(run.Results) != 16 {
		t.Fatalf("baseline run status=%s results=%d", run.Status, len(run.Results))
	}
	if run.PolicyID != "policy-v1" {
		t.Fatalf("baseline must use policy-v1, got %s", run.PolicyID)
	}
	byEvent := map[string]*store.Verdict{}
	for _, v := range run.Results {
		if v.PolicyID != "policy-v1" || v.TestEndpointVer != "test-endpoint-v3" {
			t.Fatalf("verdict policy/endpoint stamp wrong: %+v", v)
		}
		byEvent[v.EventID] = v
	}
	events := st.Events()
	find := func(sub string) *store.Verdict {
		for _, e := range events {
			if strings.Contains(e.BlockedURI, sub) {
				return byEvent[e.ID]
			}
		}
		t.Fatalf("event containing %q not found", sub)
		return nil
	}
	if v := find("tracker.example.org"); v.Decision != csp.DecisionBlocked {
		t.Fatalf("tracker should be blocked under v1, got %s", v.Decision)
	}
	if v := find("data:image/svg"); v.Decision != csp.DecisionAllowed {
		t.Fatalf("data image should be allowed under v1, got %s (%s)", v.Decision, v.Reason)
	}
	if v := find("fonts.example.net/css"); v.Decision != csp.DecisionAllowed {
		t.Fatalf("known font host should be allowed under v1, got %s", v.Decision)
	}
	if v := find("embed.video.example.com"); v.Decision != csp.DecisionBlocked {
		t.Fatalf("frame-src 'none' should block embed, got %s", v.Decision)
	}
}

func TestPolicyChangeReplaysOnlyAffectedAndKeepsHistory(t *testing.T) {
	st := newTestStore(t)
	eng := NewEngine(st)
	base := runAll(t, st, eng, "run-base")

	v1 := st.CurrentPolicy().Text
	v2 := strings.Replace(v1,
		"script-src 'self' https://cdn.example.net https://js.example.com",
		"script-src 'self' https://cdn.example.net https://js.example.com https://tracker.example.org https://widgets.blog-cdn.example.net", 1)
	upd, err := st.AddPolicyVersion(v2, "add tracker + comments")
	if err != nil {
		t.Fatalf("add policy v2: %v", err)
	}
	if upd.Version.ID != "policy-v2" || len(upd.Changes) != 1 || upd.Changes[0].Directive != "script-src" {
		t.Fatalf("unexpected update result: %+v", upd.Changes)
	}

	req := Request{
		Trigger:           "policy-change",
		Scope:             store.Scope{Kind: "affected"},
		PolicyID:          upd.Version.ID,
		PreviousPolicyID:  upd.Previous.ID,
		ChangedDirectives: upd.ChangeNames,
	}
	affected, err := eng.PreviewAffected(req)
	if err != nil {
		t.Fatalf("preview affected: %v", err)
	}
	if len(affected) != 4 {
		t.Fatalf("expected 4 script-governed events, got %d", len(affected))
	}
	for _, e := range affected {
		if e.Directive != "script-src" {
			t.Fatalf("affected event %s has directive %s", e.ID, e.Directive)
		}
	}

	run2, err := eng.Execute(context.Background(), req, "run-v2")
	if err != nil {
		t.Fatalf("affected execute: %v", err)
	}
	if err := st.AppendRun(run2); err != nil {
		t.Fatalf("append v2 run: %v", err)
	}
	if len(run2.Results) != 4 || run2.PolicyID != "policy-v2" {
		t.Fatalf("v2 run scope wrong: %d results policy %s", len(run2.Results), run2.PolicyID)
	}
	byURI := map[string]*store.Verdict{}
	for _, v := range run2.Results {
		ev, _ := st.Event(v.EventID)
		byURI[ev.BlockedURI] = v
	}
	if byURI["https://tracker.example.org/analytics.js"].Decision != csp.DecisionAllowed {
		t.Fatal("tracker must be allowed after script-src update")
	}
	if byURI["https://widgets.blog-cdn.example.net/comment-widget.js"].Decision != csp.DecisionAllowed {
		t.Fatal("comment widget must be allowed after script-src update")
	}
	if byURI["https://legacy-cdn.example.com/lib/jquery-3.6.min.js"].Decision != csp.DecisionBlocked {
		t.Fatal("legacy CDN not added must stay blocked")
	}
	if byURI["inline"].Decision != csp.DecisionBlocked {
		t.Fatal("inline script without unsafe-inline must stay blocked")
	}

	// History is append-only and the baseline run still carries policy-v1.
	runs := st.Runs()
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs, got %d", len(runs))
	}
	if runs[0].ID != base.ID || runs[0].PolicyID != "policy-v1" || len(runs[0].Results) != 16 {
		t.Fatal("baseline run was mutated or lost")
	}

	tracker := func() string {
		for _, e := range st.Events() {
			if strings.Contains(e.BlockedURI, "tracker.example.org") {
				return e.ID
			}
		}
		t.Fatal("tracker event missing")
		return ""
	}()
	tl := st.EventTimeline(tracker)
	if len(tl) != 2 {
		t.Fatalf("tracker timeline length=%d", len(tl))
	}
	if tl[0].PolicyID != "policy-v1" || tl[0].Verdict.Decision != csp.DecisionBlocked {
		t.Fatalf("old verdict not preserved under v1: %+v", tl[0])
	}
	if tl[1].PolicyID != "policy-v2" || tl[1].Verdict.Decision != csp.DecisionAllowed {
		t.Fatalf("new verdict not recorded under v2: %+v", tl[1])
	}

	// An unaffected style event has no v2 verdict; its latest stays the v1 one.
	var styleEventID string
	for _, e := range st.Events() {
		if strings.Contains(e.BlockedURI, "style-cdn.example.com") {
			styleEventID = e.ID
		}
	}
	styleTL := st.EventTimeline(styleEventID)
	if len(styleTL) != 1 || styleTL[0].PolicyID != "policy-v1" {
		t.Fatalf("unaffected event must keep only its v1 history, got %+v", styleTL)
	}
}

func TestGroupScopedReplay(t *testing.T) {
	st := newTestStore(t)
	eng := NewEngine(st)

	styleKey := group.Key(group.DimensionDirective, &model.Event{Directive: "style-src", BlockedURI: "https://x.test/a.css"})
	if styleKey != "style-src" {
		t.Fatalf("directive key=%q", styleKey)
	}
	run, err := eng.Execute(context.Background(), Request{
		Scope: store.Scope{Kind: "group", Dimension: group.DimensionDirective, Key: "style-src"},
	}, "run-group-style")
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Results) != 3 {
		t.Fatalf("style-src group should contain 3 events, got %d", len(run.Results))
	}

	pageKey := "https://blog.example.com/post/42"
	run2, err := eng.Execute(context.Background(), Request{
		Scope: store.Scope{Kind: "group", Dimension: group.DimensionPage, Key: pageKey},
	}, "run-group-page")
	if err != nil {
		t.Fatal(err)
	}
	if len(run2.Results) != 5 {
		t.Fatalf("blog page group should contain 5 events, got %d", len(run2.Results))
	}
}

func TestCancelStopsReplay(t *testing.T) {
	st := newTestStore(t)
	eng := NewEngine(st)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(120 * time.Millisecond)
		cancel()
	}()
	run, err := eng.Execute(ctx, Request{Scope: store.Scope{Kind: "all"}, StepDelayMS: 100}, "run-cancel")
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "canceled" || !run.Canceled {
		t.Fatalf("expected canceled run, got status=%s canceled=%v", run.Status, run.Canceled)
	}
	if len(run.Results) >= 16 {
		t.Fatalf("cancel should leave partial results, got %d", len(run.Results))
	}
}

func TestUnknownPolicyAndScopeErrors(t *testing.T) {
	st := newTestStore(t)
	eng := NewEngine(st)
	if _, err := eng.Execute(context.Background(), Request{PolicyID: "policy-nope"}, "r"); err == nil {
		t.Fatal("unknown policy must error")
	}
	if _, err := eng.Execute(context.Background(), Request{Scope: store.Scope{Kind: "weird"}}, "r"); err == nil {
		t.Fatal("unknown scope must error")
	}
}
