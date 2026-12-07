package langswitch

import (
	"testing"
	"time"
)

func waitSettled() { time.Sleep(100 * time.Millisecond) }

func TestRapidSwitchCommitsOnlyLast(t *testing.T) {
	sim := NewSimulator()
	for _, l := range []string{"zh", "en", "ja", "fr"} {
		sim.Latency[l] = 30 * time.Millisecond
	}
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	c.Switch("main", "zh")
	c.Switch("main", "en")
	c.Switch("main", "ja")
	<-c.Switch("main", "fr")
	waitSettled()
	if got := c.Snapshot().Bundle.Lang; got != "fr" {
		t.Fatalf("displayed = %s, want fr", got)
	}
	if got := c.Saved().Lang; got != "fr" {
		t.Fatalf("saved = %s, want fr", got)
	}
	commits := 0
	for _, e := range c.Events() {
		if e.Action == "commit" {
			commits++
			if e.Lang != "fr" {
				t.Fatalf("committed non-final language %s", e.Lang)
			}
		}
	}
	if commits != 1 {
		t.Fatalf("commits = %d, want exactly 1", commits)
	}
}

func TestLateArrivalCannotOverwrite(t *testing.T) {
	sim := NewSimulator()
	sim.Latency["en"] = 60 * time.Millisecond
	sim.Stubborn["en"] = true
	sim.Latency["ja"] = 5 * time.Millisecond
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	c.Switch("main", "en")
	<-c.Switch("main", "ja")
	waitSettled()
	if got := c.Snapshot().Bundle.Lang; got != "ja" {
		t.Fatalf("displayed = %s, want ja (stale en must not overwrite)", got)
	}
	found := false
	for _, e := range c.Events() {
		if e.Action == "discard-stale" && e.Lang == "en" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected discard-stale event for late en result")
	}
}

func TestFailureKeepsPreviousCompleteLanguage(t *testing.T) {
	sim := NewSimulator()
	sim.FailLangs["fr"] = true
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	<-c.Switch("main", "fr")
	if got := c.Snapshot().Bundle.Lang; got != "zh" {
		t.Fatalf("displayed = %s, want zh after failed switch", got)
	}
	if got := c.Saved().Lang; got != "zh" {
		t.Fatalf("saved = %s, want zh after failed switch", got)
	}
}

// 标题与动态提示在同一事务中更新：切换全程 Snapshot 不混语言。
func TestNoMixedLanguageDuringSwitch(t *testing.T) {
	sim := NewSimulator()
	sim.Latency["en"] = 80 * time.Millisecond
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	c.Switch("main", "en")
	titles := map[string]string{"zh": "运行时语言切换", "en": "Runtime Language Switch"}
	hints := map[string]string{"zh": "已保存", "en": "Saved"}
	for i := 0; i < 40; i++ {
		v := c.Snapshot()
		if v.Bundle == nil {
			continue
		}
		lang := v.Bundle.Lang
		if v.Bundle.Title != titles[lang] || v.Bundle.Hints["hint.saved"] != hints[lang] {
			t.Fatalf("mixed render: lang=%s title=%q hint=%q",
				lang, v.Bundle.Title, v.Bundle.Hints["hint.saved"])
		}
		time.Sleep(3 * time.Millisecond)
	}
}

func TestPartialBundleRejectedAtomically(t *testing.T) {
	sim := NewSimulator()
	sim.Partial["en"] = true
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	<-c.Switch("main", "en")
	v := c.Snapshot()
	if v.Bundle.Lang != "zh" || v.Bundle.Title != "运行时语言切换" {
		t.Fatalf("partial bundle leaked into view: %+v", v.Bundle)
	}
}

// 源对象删除后：展示、保存与执行记录相互吻合。
func TestSourceDeletedConsistency(t *testing.T) {
	sim := NewSimulator()
	sim.Latency["en"] = 50 * time.Millisecond
	sim.Stubborn["en"] = true
	c := NewCoordinator()
	c.RegisterSource("main", sim)
	<-c.Switch("main", "zh")
	c.Switch("main", "en")
	time.Sleep(10 * time.Millisecond)
	c.DeleteSource("main")
	waitSettled()
	displayed := c.Snapshot().Bundle.Lang
	saved := c.Saved().Lang
	if displayed != "zh" || saved != "zh" {
		t.Fatalf("displayed=%s saved=%s, want both zh", displayed, saved)
	}
	deleted := false
	for _, e := range c.Events() {
		if e.Action == "discard-deleted" && e.Lang == "en" {
			deleted = true
		}
		if e.Action == "commit" && e.Lang == "en" {
			t.Fatal("deleted source result was committed")
		}
	}
	if !deleted {
		t.Fatal("expected discard-deleted event for en")
	}
}

func TestSwitchToDeletedSourceImmediately(t *testing.T) {
	c := NewCoordinator()
	<-c.Switch("ghost", "en") // 源从未注册
	if c.Snapshot().Bundle != nil {
		t.Fatal("no bundle should be committed for missing source")
	}
}
