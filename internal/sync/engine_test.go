package sync_test

import (
	"errors"
	"testing"

	"bilingualsync/internal/model"
	"bilingualsync/internal/store"
	"bilingualsync/internal/sync"
)

func sampleRequest(chaos *model.ChaosConfig) model.SyncRequest {
	return model.SyncRequest{
		Source: model.Source{
			App: "go-test", ClientID: "client-test", SessionID: "session-test",
			User: "tester", Entry: "go-test", Trigger: "sync-changed",
		},
		Mode:   "filtered-changes",
		Filter: "changed",
		Chaos:  chaos,
		Items: []model.SyncItem{
			{CID: "C-0001", Zh: "第一段中文", En: "First English", Rev: 2},
			{CID: "C-0002", Zh: "第二段中文", En: "Second English", Rev: 1},
			{CID: "C-0003", Zh: "第三段中文", En: "Third English", Rev: 1},
		},
	}
}

func recordByCID(run *model.Run, cid string) model.ItemRecord {
	for _, rec := range run.Items {
		if rec.CID == cid {
			return rec
		}
	}
	return model.ItemRecord{}
}

// TestMixedOutcomesAndSecondRunSkipsCompleted is the core repeatable scenario:
// run 1 has success + injected failure; run 2 skips completed CIDs and retries
// the failed one to success; run 3 skips everything.
func TestMixedOutcomesAndSecondRunSkipsCompleted(t *testing.T) {
	st := store.New()
	engine := sync.New(st)
	chaos := &model.ChaosConfig{Enabled: true, FailCIDs: []string{"C-0002"}, FailOnce: true}

	run1, err := engine.Execute(sampleRequest(chaos))
	if err != nil {
		t.Fatalf("run1 Execute: %v", err)
	}
	if run1.Total != 3 || run1.Success != 2 || run1.Failed != 1 || run1.Skipped != 0 {
		t.Fatalf("run1 counts = total%d ok%d fail%d skip%d", run1.Total, run1.Success, run1.Failed, run1.Skipped)
	}
	failed := recordByCID(run1, "C-0002")
	if failed.Status != model.StatusFailed || failed.Code != sync.CodeInjectedTimeout || failed.Attempt != 1 {
		t.Fatalf("C-0002 run1 record = %+v", failed)
	}
	if recordByCID(run1, "C-0001").Status != model.StatusSuccess {
		t.Fatalf("C-0001 should succeed in run1")
	}
	if run1.Source.ClientID != "client-test" || run1.Source.Trigger != "sync-changed" {
		t.Fatalf("run source not preserved: %+v", run1.Source)
	}

	run2, err := engine.Execute(sampleRequest(chaos))
	if err != nil {
		t.Fatalf("run2 Execute: %v", err)
	}
	if run2.Success != 1 || run2.Failed != 0 || run2.Skipped != 2 {
		t.Fatalf("run2 counts = ok%d fail%d skip%d", run2.Success, run2.Failed, run2.Skipped)
	}
	for _, cid := range []string{"C-0001", "C-0003"} {
		rec := recordByCID(run2, cid)
		if rec.Status != model.StatusSkipped || rec.Code != sync.CodeAlreadyCompleted {
			t.Fatalf("%s run2 = %+v, want skipped/ALREADY_COMPLETED", cid, rec)
		}
	}
	retry := recordByCID(run2, "C-0002")
	if retry.Status != model.StatusSuccess || retry.Attempt != 2 || retry.UpstreamID == "" {
		t.Fatalf("C-0002 retry record = %+v, want success attempt 2", retry)
	}

	run3, err := engine.Execute(sampleRequest(chaos))
	if err != nil {
		t.Fatalf("run3 Execute: %v", err)
	}
	if run3.Skipped != 3 || run3.Success != 0 || run3.Failed != 0 {
		t.Fatalf("run3 counts = ok%d fail%d skip%d", run3.Success, run3.Failed, run3.Skipped)
	}

	if cps := st.Checkpoints(); len(cps) != 3 {
		t.Fatalf("checkpoints = %d, want 3", len(cps))
	}
	if records := st.ItemRecords(); len(records) != 9 {
		t.Fatalf("global item ledger = %d records, want 9", len(records))
	}
	runs := st.Runs()
	if len(runs) != 3 || runs[0].ID != "run-1" || runs[2].ID != "run-3" {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestExplicitMockFailAndContentSentinel(t *testing.T) {
	st := store.New()
	engine := sync.New(st)
	req := sampleRequest(nil)
	req.Items = []model.SyncItem{
		{CID: "C-0010", Zh: "正常内容", En: "normal"},
		{CID: "C-0011", Zh: "带标记 [[MOCK_FAIL]] 的内容", En: "sentinel"},
		{CID: "C-0012", Zh: "显式失败", En: "explicit", MockFail: true},
	}
	run, err := engine.Execute(req)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if run.Success != 1 || run.Failed != 2 {
		t.Fatalf("counts ok=%d fail=%d", run.Success, run.Failed)
	}
	if rec := recordByCID(run, "C-0011"); rec.Code != sync.CodeContentRejected {
		t.Fatalf("sentinel code = %q", rec.Code)
	}
	if rec := recordByCID(run, "C-0012"); rec.Code != sync.CodeItemInjected {
		t.Fatalf("explicit fail code = %q", rec.Code)
	}
}

func TestChangedTextUnderSameCIDIsNewVersion(t *testing.T) {
	st := store.New()
	engine := sync.New(st)
	req := sampleRequest(nil)
	req.Items = []model.SyncItem{{CID: "C-0001", Zh: "版本一", En: "v1", Rev: 1}}
	run1, err := engine.Execute(req)
	if err != nil {
		t.Fatal(err)
	}
	h1 := recordByCID(run1, "C-0001").ContentHash

	req.Items[0].Zh = "版本二（源文再次变化）"
	req.Items[0].Rev = 2
	run2, err := engine.Execute(req)
	if err != nil {
		t.Fatal(err)
	}
	rec2 := recordByCID(run2, "C-0001")
	if rec2.Status != model.StatusSuccess {
		t.Fatalf("changed CID should reprocess, got %s/%s", rec2.Status, rec2.Code)
	}
	if rec2.ContentHash == h1 {
		t.Fatal("content hash must change when text changes")
	}
	cp, ok := st.Checkpoint("C-0001")
	if !ok || cp.ContentHash != rec2.ContentHash {
		t.Fatalf("checkpoint should track newest hash: %+v", cp)
	}

	run3, err := engine.Execute(req)
	if err != nil {
		t.Fatal(err)
	}
	if rec := recordByCID(run3, "C-0001"); rec.Status != model.StatusSkipped {
		t.Fatalf("same new version should be skipped next run, got %s", rec.Status)
	}
}

func TestEmptyItemsRejected(t *testing.T) {
	engine := sync.New(store.New())
	_, err := engine.Execute(model.SyncRequest{Source: model.Source{App: "t"}})
	if !errors.Is(err, sync.ErrEmptyItems) {
		t.Fatalf("err = %v, want ErrEmptyItems", err)
	}
}

func TestResetClearsTraceState(t *testing.T) {
	st := store.New()
	engine := sync.New(st)
	if _, err := engine.Execute(sampleRequest(nil)); err != nil {
		t.Fatal(err)
	}
	st.Reset()
	if len(st.Runs()) != 0 || len(st.Requests()) != 0 || len(st.Checkpoints()) != 0 || len(st.ItemRecords()) != 0 {
		t.Fatal("reset did not clear all trace state")
	}
	run, err := engine.Execute(sampleRequest(nil))
	if err != nil {
		t.Fatal(err)
	}
	if run.ID != "run-1" || run.Success != 3 {
		t.Fatalf("after reset sequences should restart: %+v", run)
	}
}
