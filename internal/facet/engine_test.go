package facet

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

func testSnap(t *testing.T) *Snapshot {
	t.Helper()
	snap := DefaultSnapshot()
	if snap == nil || len(snap.Records) != 26 {
		t.Fatalf("expected 26 mock records, got %v", snap)
	}
	return snap
}

func optionView(p *Payload, facetKey, value string) OptionView {
	for _, f := range p.Facets {
		if f.Key != facetKey {
			continue
		}
		for _, o := range f.Options {
			if o.Value == value {
				return o
			}
		}
	}
	return OptionView{}
}

func chipFor(p *Payload, facetKey, value string) (ChipView, bool) {
	for _, c := range p.ActiveChips {
		if c.FacetKey == facetKey && c.Value == value {
			return c, true
		}
	}
	return ChipView{}, false
}

func TestSnapshotFixtureIntegrity(t *testing.T) {
	snap := testSnap(t)
	ids := map[string]bool{}
	for i, r := range snap.Records {
		if r.ID == "" {
			t.Fatalf("record %d has empty id", i)
		}
		if ids[r.ID] {
			t.Fatalf("duplicate stable record id %s", r.ID)
		}
		ids[r.ID] = true
		if r.Rank != i {
			t.Fatalf("record %s rank=%d want %d", r.ID, r.Rank, i)
		}
		for fk, values := range r.Values {
			found := false
			for _, f := range snap.Facets {
				if f.Key != fk {
					continue
				}
				for _, ov := range f.Options {
					for _, v := range values {
						if ov.Value == v {
							found = true
						}
					}
				}
			}
			if !found {
				t.Fatalf("record %s references unknown facet value %s=%v", r.ID, fk, values)
			}
		}
	}

	skipped := 0
	for _, f := range snap.Facets {
		seen := map[string]bool{}
		for _, o := range f.Options {
			if seen[o.Value] {
				t.Fatalf("duplicate option %s/%s", f.Key, o.Value)
			}
			seen[o.Value] = true
			if o.Skipped {
				skipped++
				if o.SkipReason == "" || o.Source.Name == "" || o.Source.Feed == "" {
					t.Fatalf("skipped option %s/%s must carry reason and source", f.Key, o.Value)
				}
				if CountOption(snap, f.Key, o.Value, nil) != 0 {
					t.Fatalf("skipped option %s/%s must have no indexed records", f.Key, o.Value)
				}
			}
		}
	}
	if skipped != 2 {
		t.Fatalf("expected 2 skipped options, got %d", skipped)
	}
	if DefaultSnapshot().Digest != snap.Digest {
		t.Fatal("snapshot digest must be deterministic across builds")
	}
}

func TestInitialPayloadUsesOneSnapshotAndOriginalOrder(t *testing.T) {
	snap := testSnap(t)
	p, err := Explore(snap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.OK || p.ResultCount != 26 || p.TotalCount != 26 {
		t.Fatalf("unexpected counts: %+v", p)
	}
	if p.Snapshot.Digest != snap.Digest || p.Snapshot.ID != SnapshotID {
		t.Fatalf("payload snapshot identity mismatch: %+v", p.Snapshot)
	}
	wantOrder := make([]string, len(snap.Records))
	for i, r := range snap.Records {
		wantOrder[i] = r.ID
	}
	if len(p.ResultOrder) != len(wantOrder) {
		t.Fatalf("order length %d want %d", len(p.ResultOrder), len(wantOrder))
	}
	for i, id := range wantOrder {
		if p.ResultOrder[i] != id || p.Records[i].ID != id {
			t.Fatalf("position %d: payload id=%s record=%s want %s", i, p.ResultOrder[i], p.Records[i].ID, id)
		}
	}

	// Every facet count must equal an independent naive count over the same snap.
	for _, f := range p.Facets {
		for _, o := range f.Options {
			want := CountOption(snap, f.Key, o.Value, nil)
			if o.Count != want || o.BaselineCount != want {
				t.Fatalf("%s/%s count=%d baseline=%d want %d", f.Key, o.Value, o.Count, o.BaselineCount, want)
			}
		}
	}
	if len(p.ActiveChips) != 0 || len(p.SkipAudit) != 2 {
		t.Fatalf("initial chips=%d audit=%d", len(p.ActiveChips), len(p.SkipAudit))
	}
}

func TestIncludeFilterKeepsStableRankOrder(t *testing.T) {
	snap := testSnap(t)
	conds := []Condition{{FacetKey: "domain", Value: "weather", Mode: ModeInclude}}
	p, err := Explore(snap, conds)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ds-001", "ds-002", "ds-003", "ds-004", "ds-005", "ds-006", "ds-025"}
	if len(p.ResultOrder) != len(want) {
		t.Fatalf("results=%v want %v", p.ResultOrder, want)
	}
	for i, id := range want {
		if p.ResultOrder[i] != id {
			t.Fatalf("order[%d]=%s want %s (full=%v)", i, p.ResultOrder[i], id, p.ResultOrder)
		}
	}
	for _, r := range p.Records {
		if !carriesValue(r, "domain", "weather") {
			t.Fatalf("non-weather record %s leaked", r.ID)
		}
	}
}

func TestExcludeConditionRemovesMatchingRecords(t *testing.T) {
	snap := testSnap(t)
	conds := []Condition{{FacetKey: "format", Value: "csv", Mode: ModeExclude}}
	p, err := Explore(snap, conds)
	if err != nil {
		t.Fatal(err)
	}
	if p.ResultCount != 16 {
		t.Fatalf("exclude csv result count=%d want 16", p.ResultCount)
	}
	for _, r := range p.Records {
		if carriesValue(r, "format", "csv") {
			t.Fatalf("csv record %s survived exclusion", r.ID)
		}
	}
	monthly := optionView(p, "freq", "monthly")
	if monthly.Count != 0 || monthly.Available {
		t.Fatalf("monthly should be unavailable after csv exclusion: %+v", monthly)
	}
	if len(monthly.Blockers) != 1 || monthly.Blockers[0].FacetKey != "format" ||
		monthly.Blockers[0].Value != "csv" || monthly.Blockers[0].Mode != ModeExclude ||
		monthly.Blockers[0].RestoredCount != 3 {
		t.Fatalf("unexpected monthly blockers: %+v", monthly.Blockers)
	}
	if monthly.Reason == "" || monthly.Blockers[0].Source.Feed == "" {
		t.Fatal("blocker reason and source must be populated")
	}
	chip, ok := chipFor(p, "format", "csv")
	if !ok || chip.Mode != ModeExclude || chip.ModeLabel != "排除" {
		t.Fatalf("exclude chip missing/wrong: %+v ok=%v", chip, ok)
	}
}

func TestFacetCountsRelaxOwnFacetAndAttributeBlockers(t *testing.T) {
	snap := testSnap(t)
	p, err := Explore(snap, []Condition{{FacetKey: "domain", Value: "weather", Mode: ModeInclude}})
	if err != nil {
		t.Fatal(err)
	}
	// Own facet is relaxed for its counts: sibling domains keep global counts.
	if w := optionView(p, "domain", "weather"); w.Count != 7 || w.State != "include" {
		t.Fatalf("weather own count/state wrong: %+v", w)
	}
	if tr := optionView(p, "domain", "transport"); tr.Count != 6 {
		t.Fatalf("transport sibling count must stay global 6, got %d", tr.Count)
	}
	// Other facets reflect the weather condition; overseas has zero weather.
	overseas := optionView(p, "region", "overseas")
	if overseas.Count != 0 || overseas.Available {
		t.Fatalf("overseas should be unavailable under weather: %+v", overseas)
	}
	if len(overseas.Blockers) != 1 {
		t.Fatalf("overseas blockers=%+v", overseas.Blockers)
	}
	b := overseas.Blockers[0]
	if b.FacetKey != "domain" || b.Value != "weather" || b.Mode != ModeInclude || b.RestoredCount != 2 {
		t.Fatalf("wrong blocker attribution: %+v", b)
	}
	if !containsAll(overseas.Reason, "气象监测", "恢复 2") {
		t.Fatalf("reason should name blocker and restored count: %q", overseas.Reason)
	}
}

func TestCombinationEmptyAndJointBlockers(t *testing.T) {
	snap := testSnap(t)
	conds := []Condition{
		{FacetKey: "domain", Value: "weather", Mode: ModeInclude},
		{FacetKey: "format", Value: "xlsx", Mode: ModeInclude},
	}
	p, err := Explore(snap, conds)
	if err != nil {
		t.Fatal(err)
	}
	if p.ResultCount != 0 || len(p.ResultOrder) != 0 || len(p.Records) != 0 {
		t.Fatalf("weather+xlsx must be empty, got %d", p.ResultCount)
	}
	if len(p.ActiveChips) != 2 {
		t.Fatalf("both conditions must remain as removable chips")
	}
	xlsx := optionView(p, "format", "xlsx")
	if xlsx.State != "include" || xlsx.Available || xlsx.Count != 0 {
		t.Fatalf("selected xlsx must stay rendered as blocked: %+v", xlsx)
	}
	overseas := optionView(p, "region", "overseas")
	if len(overseas.Blockers) != 2 || !overseas.Blockers[0].Joint || !overseas.Blockers[1].Joint {
		t.Fatalf("overseas needs joint removal of both conditions: %+v", overseas.Blockers)
	}
	mit := optionView(p, "license", "mit")
	restored := map[string]int{}
	for _, b := range mit.Blockers {
		restored[b.FacetKey+"."+b.Value] = b.RestoredCount
	}
	if restored["domain.weather"] != 1 || restored["format.xlsx"] != 1 {
		t.Fatalf("mit direct blockers wrong: %+v", restored)
	}
}

func TestRemoveOneConditionRestoresOnlyRelatedCandidates(t *testing.T) {
	snap := testSnap(t)
	d3 := []Condition{
		{FacetKey: "domain", Value: "transport", Mode: ModeInclude},
		{FacetKey: "freq", Value: "realtime", Mode: ModeInclude},
		{FacetKey: "region", Value: "south", Mode: ModeInclude},
	}
	p3, err := Explore(snap, d3)
	if err != nil {
		t.Fatal(err)
	}
	api3 := optionView(p3, "format", "api")
	if api3.Available || api3.Count != 0 {
		t.Fatalf("api must be blocked in D3: %+v", api3)
	}
	var southBlocker *BlockerView
	for i := range api3.Blockers {
		if api3.Blockers[i].FacetKey == "region" && api3.Blockers[i].Value == "south" {
			southBlocker = &api3.Blockers[i]
		}
	}
	if southBlocker == nil || southBlocker.RestoredCount != 2 {
		t.Fatalf("api blockers must attribute south with restore=2: %+v", api3.Blockers)
	}

	// Clearing only the south chip yields D2: api recovers, south stays blocked.
	d2 := d3[:2]
	p2, err := Explore(snap, d2)
	if err != nil {
		t.Fatal(err)
	}
	if p2.ResultCount != 2 || p2.ResultOrder == nil || p2.ResultOrder[0] != "ds-010" || p2.ResultOrder[1] != "ds-011" {
		t.Fatalf("D2 results wrong: %+v order=%v", p2.ResultCount, p2.ResultOrder)
	}
	api2 := optionView(p2, "format", "api")
	if !api2.Available || api2.Count != 2 {
		t.Fatalf("removing south must restore api candidates: %+v", api2)
	}
	south2 := optionView(p2, "region", "south")
	if south2.Available || south2.Count != 0 || len(south2.Blockers) == 0 {
		t.Fatalf("south must remain unavailable under transport+realtime: %+v", south2)
	}
	for _, b := range south2.Blockers {
		if b.FacetKey == "region" {
			t.Fatal("removed condition must not appear as a blocker")
		}
	}
	if len(p2.ActiveChips) != 2 {
		t.Fatalf("only the removed chip should be gone: %d chips", len(p2.ActiveChips))
	}
}

func TestClearAllRestoresOriginalOrderAndSnapshotUntouched(t *testing.T) {
	snap := testSnap(t)
	original := make([]string, len(snap.Records))
	for i, r := range snap.Records {
		original[i] = r.ID
	}
	sequences := [][]Condition{
		{{FacetKey: "domain", Value: "weather", Mode: ModeInclude}},
		{{FacetKey: "format", Value: "csv", Mode: ModeExclude}},
		{
			{FacetKey: "domain", Value: "transport", Mode: ModeInclude},
			{FacetKey: "freq", Value: "realtime", Mode: ModeInclude},
			{FacetKey: "region", Value: "south", Mode: ModeInclude},
		},
		{{FacetKey: "domain", Value: "energy", Mode: ModeInclude}},
	}
	for _, seq := range sequences {
		if _, err := Explore(snap, seq); err != nil {
			t.Fatal(err)
		}
	}
	cleared, err := Explore(snap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.ResultCount != len(original) {
		t.Fatalf("clear-all count=%d want %d", cleared.ResultCount, len(original))
	}
	for i, id := range original {
		if cleared.ResultOrder[i] != id {
			t.Fatalf("clear-all order[%d]=%s want %s; full=%v", i, cleared.ResultOrder[i], id, cleared.ResultOrder)
		}
		if snap.Records[i].ID != id || snap.Records[i].Rank != i {
			t.Fatal("snapshot was mutated by Explore")
		}
	}
}

func TestSelectedSkippedValueRemainsRemovableWithAuditReasonSource(t *testing.T) {
	snap := testSnap(t)
	conds := []Condition{{FacetKey: "domain", Value: "energy", Mode: ModeInclude}}
	p, err := Explore(snap, conds)
	if err != nil {
		t.Fatal(err)
	}
	if p.ResultCount != 0 {
		t.Fatalf("skipped domain yields no records, got %d", p.ResultCount)
	}
	energy := optionView(p, "domain", "energy")
	if !energy.Skipped || energy.State != "include" || energy.Available {
		t.Fatalf("skipped selected option view wrong: %+v", energy)
	}
	if energy.Reason == "" || energy.Source.Feed != "grid-meter/v1" {
		t.Fatalf("skipped option must keep reason+source: %+v", energy)
	}
	chip, ok := chipFor(p, "domain", "energy")
	if !ok || chip.Mode != ModeInclude {
		t.Fatalf("selected skipped value must still produce a removable chip: %+v %v", chip, ok)
	}
	var audit *SkipItemView
	for i := range p.SkipAudit {
		a := &p.SkipAudit[i]
		if a.FacetKey == "domain" && a.Value == "energy" {
			audit = a
		}
	}
	if audit == nil || audit.Kind != SkipKindPayloadSkipped || !audit.Selected {
		t.Fatalf("skip audit entry missing/wrong: %+v", audit)
	}
	if audit.Reason == "" || audit.Source.Name == "" || audit.Source.Feed == "" {
		t.Fatal("audit entry must expose reason and source")
	}

	// Removing the skipped condition restores the full catalog order.
	restored, err := Explore(snap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ResultCount != 26 || len(restored.ActiveChips) != 0 {
		t.Fatalf("removing skipped chip did not restore catalog: count=%d chips=%d", restored.ResultCount, len(restored.ActiveChips))
	}
}

func TestValidationErrorsCarryReasons(t *testing.T) {
	snap := testSnap(t)
	cases := []struct {
		name string
		cond Condition
		code string
	}{
		{"bad mode", Condition{FacetKey: "domain", Value: "weather", Mode: "maybe"}, "invalid_mode"},
		{"unknown facet", Condition{FacetKey: "nope", Value: "x", Mode: ModeInclude}, "unknown_facet"},
		{"unknown value", Condition{FacetKey: "domain", Value: "tornado", Mode: ModeInclude}, "unknown_facet_value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Explore(snap, []Condition{tc.cond})
			var ce *ConditionError
			if !errors.As(err, &ce) || ce.Code != tc.code {
				t.Fatalf("expected ConditionError code %s, got %v", tc.code, err)
			}
			if ce.Reason == "" {
				t.Fatal("validation error must include a renderable reason")
			}
		})
	}
	_, err := Explore(snap, []Condition{
		{FacetKey: "domain", Value: "weather", Mode: ModeInclude},
		{FacetKey: "domain", Value: "weather", Mode: ModeExclude},
	})
	var ce *ConditionError
	if !errors.As(err, &ce) || ce.Code != "conflicting_condition" {
		t.Fatalf("expected conflicting_condition, got %v", err)
	}
}

func TestExploreConcurrentOnSharedSnapshot(t *testing.T) {
	snap := testSnap(t)
	condSets := [][]Condition{
		nil,
		{{FacetKey: "domain", Value: "weather", Mode: ModeInclude}},
		{{FacetKey: "format", Value: "csv", Mode: ModeExclude}},
		{{FacetKey: "domain", Value: "transport", Mode: ModeInclude}, {FacetKey: "freq", Value: "realtime", Mode: ModeInclude}},
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p, err := Explore(snap, condSets[i%len(condSets)])
			if err != nil {
				errCh <- err
				return
			}
			if p.Snapshot.Digest != snap.Digest {
				errCh <- errors.New("digest mismatch under concurrency")
			}
		}(g)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
