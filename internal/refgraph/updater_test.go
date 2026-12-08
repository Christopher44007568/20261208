package refgraph_test

import (
	"fmt"
	"sync"
	"testing"

	"strings"

	"refgraph-editor/internal/refgraph"
)

func newTestUpdater(t *testing.T) *refgraph.Updater {
	t.Helper()
	return refgraph.NewUpdater(refgraph.NewMemoryRepository())
}

func refByID(t *testing.T, st refgraph.GraphData, id string) refgraph.Reference {
	t.Helper()
	for _, r := range st.References {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("reference %s not found", id)
	return refgraph.Reference{}
}

func TestSeedClassificationCountsAndReasons(t *testing.T) {
	st := newTestUpdater(t).State()
	if st.Version != 1 {
		t.Fatalf("seed version = %d, want 1", st.Version)
	}
	h := st.Health
	if h.ValidCount != 4 || h.CircularCount != 4 || h.DanglingCount != 1 {
		t.Fatalf("health = valid %d circular %d dangling %d, want 4/4/1",
			h.ValidCount, h.CircularCount, h.DanglingCount)
	}
	wantCircular := map[string]bool{"R-1002": true, "R-1003": true, "R-1004": true, "R-1009": true}
	for _, r := range h.CircularRefs {
		if !wantCircular[r.ID] {
			t.Errorf("unexpected circular ref %s", r.ID)
		}
		if r.Status != refgraph.StatusCircular || !r.Cycle || r.Reason == "" {
			t.Errorf("circular ref %s not fully marked: %+v", r.ID, r)
		}
	}
	dangling := h.DanglingRefs[0]
	if dangling.ID != "R-1007" || !dangling.Dangling || dangling.Status != refgraph.StatusDangling {
		t.Fatalf("dangling ref = %+v, want R-1007", dangling)
	}
	if got := dangling.Reason; !strings.Contains(got, "ATT-900") || !strings.Contains(got, "匹配不到") {
		t.Fatalf("dangling reason lacks biz number/cause: %q", got)
	}
}

func TestRenameCH002UpdatesOnlyValidLinks(t *testing.T) {
	u := newTestUpdater(t)
	res, st, err := u.Rename("CH-002", "登录与身份验证")
	if err != nil {
		t.Fatalf("Rename failed: %v", err)
	}
	if res.OldName != "登录与认证" || res.Target.BizNo != "CH-002" || res.Target.Name != "登录与身份验证" {
		t.Fatalf("rename result target mismatch: %+v", res.Target)
	}
	if res.UpdatedCount != 1 || len(res.Updated) != 1 {
		t.Fatalf("updated = %+v, want exactly R-1001", res.Updated)
	}
	ch := res.Updated[0]
	if ch.ReferenceID != "R-1001" || ch.OldText != "登录与认证" || ch.NewText != "登录与身份验证" {
		t.Fatalf("RenameChange mismatch: %+v", ch)
	}
	if res.CircularCount != 1 || len(res.Circular) != 1 || res.Circular[0].ID != "R-1004" {
		t.Fatalf("circular isolated = %+v, want R-1004", res.Circular)
	}

	r1001 := refByID(t, st, "R-1001")
	if r1001.Text != "登录与身份验证" || r1001.Status != refgraph.StatusValid {
		t.Fatalf("R-1001 not rewritten/valid: %+v", r1001)
	}
	r1004 := refByID(t, st, "R-1004")
	if r1004.Text != "登录与认证" || r1004.Status != refgraph.StatusCircular {
		t.Fatalf("R-1004 must stay old text and circular: %+v", r1004)
	}
	r1007 := refByID(t, st, "R-1007")
	if r1007.Text != "旧版截图（已归档）" || r1007.Status != refgraph.StatusDangling {
		t.Fatalf("R-1007 must remain dangling/untouched: %+v", r1007)
	}
	if st.Version != 2 || !st.CanUndo || st.UndoLabel == "" {
		t.Fatalf("post-rename state meta wrong: version=%d canUndo=%v label=%q",
			st.Version, st.CanUndo, st.UndoLabel)
	}
}

func TestRenameCH001KeepsCircularText(t *testing.T) {
	u := newTestUpdater(t)
	res, st, err := u.Rename("CH-001", "产品总览")
	if err != nil {
		t.Fatalf("Rename failed: %v", err)
	}
	if res.UpdatedCount != 1 || res.Updated[0].ReferenceID != "R-1008" {
		t.Fatalf("updated = %+v, want R-1008 only", res.Updated)
	}
	r1008 := refByID(t, st, "R-1008")
	if r1008.Text != "产品总览" {
		t.Fatalf("R-1008 text = %q, want 产品总览", r1008.Text)
	}
	r1009 := refByID(t, st, "R-1009")
	if r1009.Text != "产品概述" || r1009.Status != refgraph.StatusCircular {
		t.Fatalf("R-1009 must keep old text while circular: %+v", r1009)
	}
}

func TestRenameFailuresAreRejectedWithReasonsAndNoStateChange(t *testing.T) {
	u := newTestUpdater(t)
	before := u.State()

	if _, _, err := u.Rename("CH-002", "   "); err == nil {
		t.Fatal("empty new name must fail")
	} else if re, ok := refgraph.AsReason(err); !ok || re.Code != refgraph.ErrInvalidInput || !strings.Contains(re.Reason, "不能为空") {
		t.Fatalf("empty name error = %v", err)
	}

	if _, _, err := u.Rename("CH-999", "新名字"); err == nil {
		t.Fatal("unknown biz no must fail")
	} else if re, ok := refgraph.AsReason(err); !ok || re.Code != refgraph.ErrNotFound || !strings.Contains(re.Reason, "CH-999") {
		t.Fatalf("unknown biz error = %v", err)
	}

	after := u.State()
	if after.Version != before.Version {
		t.Fatalf("failed rename bumped version %d -> %d", before.Version, after.Version)
	}
	if after.CanUndo {
		t.Fatal("failed rename must not push undo history")
	}
	if n, _ := refgraph.FindNode(after.Nodes, "CH-002"); n.Name != "登录与认证" {
		t.Fatalf("CH-002 name changed after failure: %q", n.Name)
	}
	if r := refByID(t, after, "R-1001"); r.Text != "登录与认证" {
		t.Fatalf("R-1001 text changed after failure: %q", r.Text)
	}
}

func TestUndoRenameRestoresTargetAndReferenceText(t *testing.T) {
	u := newTestUpdater(t)
	if _, _, err := u.Rename("CH-002", "登录与身份验证"); err != nil {
		t.Fatal(err)
	}
	undo, st, err := u.Undo()
	if err != nil {
		t.Fatalf("Undo failed: %v", err)
	}
	if !strings.Contains(undo.Label, "重命名") {
		t.Fatalf("undo label = %q", undo.Label)
	}
	if n, _ := refgraph.FindNode(st.Nodes, "CH-002"); n.Name != "登录与认证" {
		t.Fatalf("undo did not restore target name: %q", n.Name)
	}
	if r := refByID(t, st, "R-1001"); r.Text != "登录与认证" || r.Status != refgraph.StatusValid {
		t.Fatalf("undo did not restore R-1001 text: %+v", r)
	}
	if r := refByID(t, st, "R-1004"); r.Text != "登录与认证" || r.Status != refgraph.StatusCircular {
		t.Fatalf("undo broke circular R-1004: %+v", r)
	}
	if st.CanUndo {
		t.Fatal("history should be empty after the only undo")
	}
	if _, _, err := u.Undo(); err == nil {
		t.Fatal("second undo must fail with a reason")
	} else if re, ok := refgraph.AsReason(err); !ok || re.Code != refgraph.ErrConflict {
		t.Fatalf("empty undo error = %v", err)
	}
}

func TestDeleteATT001ListsDependenciesThenIsolatesAndUndoRestores(t *testing.T) {
	u := newTestUpdater(t)
	deps, node, err := u.Dependencies("ATT-001")
	if err != nil {
		t.Fatalf("Dependencies failed: %v", err)
	}
	if node.BizNo != "ATT-001" || len(deps) != 1 {
		t.Fatalf("ATT-001 deps = %+v node=%+v, want one R-1006", deps, node)
	}
	if deps[0].Reference.ID != "R-1006" || deps[0].SourceBizNo != "CH-003" || deps[0].SourceName != "数据导出" {
		t.Fatalf("dependency mismatch: %+v", deps[0])
	}

	res, st, err := u.DeleteNode("ATT-001")
	if err != nil {
		t.Fatalf("DeleteNode failed: %v", err)
	}
	if res.RemovedNode == nil || res.RemovedNode.BizNo != "ATT-001" {
		t.Fatalf("removed node = %+v", res.RemovedNode)
	}
	if !stringSliceContains(res.RemovedReferenceIDs, "R-1008") {
		t.Fatalf("outgoing R-1008 should be removed: %v", res.RemovedReferenceIDs)
	}
	if len(res.DanglingReferenceIDs) != 1 || res.DanglingReferenceIDs[0] != "R-1006" {
		t.Fatalf("incoming R-1006 should be isolated dangling: %v", res.DanglingReferenceIDs)
	}
	if len(st.Nodes) != 6 || len(st.References) != 8 {
		t.Fatalf("after delete nodes=%d refs=%d, want 6/8", len(st.Nodes), len(st.References))
	}
	if st.Health.DanglingCount != 2 || st.Health.ValidCount != 2 || st.Health.CircularCount != 4 {
		t.Fatalf("post-delete health = %+v", st.Health)
	}
	r1006 := refByID(t, st, "R-1006")
	if r1006.Status != refgraph.StatusDangling || !strings.Contains(r1006.Reason, "ATT-001") {
		t.Fatalf("R-1006 should be dangling with ATT-001 reason: %+v", r1006)
	}

	_, st, err = u.Undo()
	if err != nil {
		t.Fatalf("undo delete failed: %v", err)
	}
	if len(st.Nodes) != 7 || len(st.References) != 9 || st.Health.DanglingCount != 1 {
		t.Fatalf("undo delete did not restore seed: nodes=%d refs=%d dangling=%d",
			len(st.Nodes), len(st.References), st.Health.DanglingCount)
	}
	if r := refByID(t, st, "R-1006"); r.Status != refgraph.StatusValid || r.Text != "架构图.png" {
		t.Fatalf("R-1006 not restored: %+v", r)
	}
	if r := refByID(t, st, "R-1008"); r.Status != refgraph.StatusValid {
		t.Fatalf("R-1008 not restored: %+v", r)
	}
}

func TestAddReferenceDirectionDefaultsAndCycle(t *testing.T) {
	u := newTestUpdater(t)
	res, st, err := u.AddReference(refgraph.AddReferenceRequest{
		SourceBizNo: "CH-003", TargetBizNo: "TERM-001",
	})
	if err != nil {
		t.Fatalf("AddReference failed: %v", err)
	}
	if res.Reference.ID != "R-1010" || res.Reference.Text != "访问令牌" {
		t.Fatalf("new ref = %+v", res.Reference)
	}
	if res.Reference.Status != refgraph.StatusValid || st.Health.ValidCount != 5 {
		t.Fatalf("new ref should be valid and valid count 5: %+v health=%+v", res.Reference, st.Health)
	}
	if !strings.Contains(res.Direction.Label, "章节") || !strings.Contains(res.Direction.Label, "术语") || res.Direction.Arrow != "→" {
		t.Fatalf("direction label wrong: %+v", res.Direction)
	}

	// Self reference is a cycle and must be marked circular immediately.
	self, _, err := u.AddReference(refgraph.AddReferenceRequest{
		SourceBizNo: "CH-001", TargetBizNo: "CH-001", Text: "自检",
	})
	if err != nil {
		t.Fatalf("self reference should be allowed: %v", err)
	}
	if self.Reference.Status != refgraph.StatusCircular || !self.Reference.Cycle {
		t.Fatalf("self ref must be circular: %+v", self.Reference)
	}

	if _, _, err := u.AddReference(refgraph.AddReferenceRequest{
		SourceBizNo: "CH-001", TargetBizNo: "GHOST-1", Text: "x",
	}); err == nil {
		t.Fatal("add to missing target must fail with reason")
	} else if re, ok := refgraph.AsReason(err); !ok || re.Code != refgraph.ErrNotFound {
		t.Fatalf("missing target error = %v", err)
	}

	if _, _, err := u.AddReference(refgraph.AddReferenceRequest{
		SourceBizNo: "CH-003", TargetBizNo: "TERM-001",
	}); err == nil {
		t.Fatal("duplicate add must fail with conflict reason")
	} else if re, ok := refgraph.AsReason(err); !ok || re.Code != refgraph.ErrConflict {
		t.Fatalf("duplicate error = %v", err)
	}
}

func TestResetRestoresSeed(t *testing.T) {
	u := newTestUpdater(t)
	if _, _, err := u.Rename("CH-001", "临时名"); err != nil {
		t.Fatal(err)
	}
	st := u.Reset()
	if st.Version != 1 || st.CanUndo || st.Health.ValidCount != 4 || st.Health.CircularCount != 4 || st.Health.DanglingCount != 1 {
		t.Fatalf("reset state wrong: %+v", st)
	}
	if n, _ := refgraph.FindNode(st.Nodes, "CH-001"); n.Name != "产品概述" {
		t.Fatalf("reset did not restore name: %q", n.Name)
	}
}
func stringSliceContains(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestUpdaterConcurrentAccessSerializesCommits(t *testing.T) {
	u := newTestUpdater(t)
	const n = 24
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := u.AddReference(refgraph.AddReferenceRequest{
				SourceBizNo: "CH-003",
				TargetBizNo: "ATT-002",
				Text:        fmt.Sprintf("并发引用-%d", i),
			})
			if err != nil {
				errs <- err
			}
			_ = u.State()
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent add failed: %v", err)
	}
	st := u.State()
	if len(st.References) != 9+n {
		t.Fatalf("references = %d, want %d", len(st.References), 9+n)
	}
	ids := map[string]bool{}
	for _, r := range st.References {
		if ids[r.ID] {
			t.Fatalf("duplicate reference id %s under concurrency", r.ID)
		}
		ids[r.ID] = true
	}
}
