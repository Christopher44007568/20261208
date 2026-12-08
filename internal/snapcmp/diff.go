package snapcmp

import (
	"reflect"
	"sort"
	"strings"
)

// DiffRecords 对比两份快照记录，自动带上各自的损坏字段标记。
func DiffRecords(base, head SnapshotRecord) DiffResult {
	changes := DiffStates(base.State, head.State, corruptRoots(base), corruptRoots(head))
	return DiffResult{
		BaseID:      base.ID,
		HeadID:      head.ID,
		Changes:     changes,
		ChangeCount: len(changes),
	}
}

// DiffStates 对两个清洗后的页面状态做字段级对比。
// baseCorrupt/headCorrupt 以契约字段路径（如 formDraft.quantity）为键，
// 命中的差异行会标注损坏来源，提醒调用方这些值来自清洗回退。
func DiffStates(base, head PageState, baseCorrupt, headCorrupt map[string]bool) []Change {
	changes := []Change{}
	add := func(def FieldDef, kind string, oldVal, newVal any) {
		c := Change{
			Path: def.Path, Category: def.Category, Label: def.Label,
			Kind: kind, Old: oldVal, New: newVal,
		}
		switch {
		case baseCorrupt[def.Path] && headCorrupt[def.Path]:
			c.CorruptIn = "AB"
		case baseCorrupt[def.Path]:
			c.CorruptIn = "A"
		case headCorrupt[def.Path]:
			c.CorruptIn = "B"
		}
		changes = append(changes, c)
	}

	for _, def := range FieldDefs {
		switch def.Path {
		case "route.hash":
			if base.Route.Hash != head.Route.Hash {
				add(def, "changed", base.Route.Hash, head.Route.Hash)
			}
		case "route.path":
			if base.Route.Path != head.Route.Path {
				add(def, "changed", base.Route.Path, head.Route.Path)
			}
		case "route.query":
			if !reflect.DeepEqual(base.Route.Query, head.Route.Query) {
				add(def, "changed", base.Route.Query, head.Route.Query)
			}
		case "filters.keyword":
			if base.Filters.Keyword != head.Filters.Keyword {
				add(def, "changed", base.Filters.Keyword, head.Filters.Keyword)
			}
		case "filters.status":
			if base.Filters.Status != head.Filters.Status {
				add(def, "changed", base.Filters.Status, head.Filters.Status)
			}
		case "filters.channel":
			if base.Filters.Channel != head.Filters.Channel {
				add(def, "changed", base.Filters.Channel, head.Filters.Channel)
			}
		case "expanded":
			added, removed := setDiff(base.Expanded, head.Expanded)
			if len(added) > 0 || len(removed) > 0 {
				c := Change{
					Path: def.Path, Category: def.Category, Label: def.Label,
					Kind: "changed", Old: base.Expanded, New: head.Expanded,
					Added: added, Removed: removed,
				}
				if baseCorrupt[def.Path] {
					c.CorruptIn = "A"
				}
				if headCorrupt[def.Path] {
					if c.CorruptIn != "" {
						c.CorruptIn = "AB"
					} else {
						c.CorruptIn = "B"
					}
				}
				changes = append(changes, c)
			}
		case "formDraft.customer":
			if base.FormDraft.Customer != head.FormDraft.Customer {
				add(def, "changed", base.FormDraft.Customer, head.FormDraft.Customer)
			}
		case "formDraft.product":
			if base.FormDraft.Product != head.FormDraft.Product {
				add(def, "changed", base.FormDraft.Product, head.FormDraft.Product)
			}
		case "formDraft.quantity":
			if base.FormDraft.Quantity != head.FormDraft.Quantity {
				add(def, "changed", base.FormDraft.Quantity, head.FormDraft.Quantity)
			}
		case "formDraft.priority":
			if base.FormDraft.Priority != head.FormDraft.Priority {
				add(def, "changed", base.FormDraft.Priority, head.FormDraft.Priority)
			}
		case "formDraft.note":
			if base.FormDraft.Note != head.FormDraft.Note {
				add(def, "changed", base.FormDraft.Note, head.FormDraft.Note)
			}
		case "scroll.worklist":
			if base.Scroll.Worklist != head.Scroll.Worklist {
				add(def, "changed", base.Scroll.Worklist, head.Scroll.Worklist)
			}
		case "scroll.page":
			if base.Scroll.Page != head.Scroll.Page {
				add(def, "changed", base.Scroll.Page, head.Scroll.Page)
			}
		}
	}

	sortChanges(changes)
	return changes
}

// setDiff 按出现顺序返回 head 相对 base 新增、以及 base 相对 head 移除的 ID。
func setDiff(base, head []string) (added, removed []string) {
	baseSet := make(map[string]bool, len(base))
	for _, id := range base {
		baseSet[id] = true
	}
	headSet := make(map[string]bool, len(head))
	for _, id := range head {
		headSet[id] = true
		if !baseSet[id] {
			added = append(added, id)
		}
	}
	for _, id := range base {
		if !headSet[id] {
			removed = append(removed, id)
		}
	}
	return added, removed
}

func sortChanges(changes []Change) {
	categoryRank := make(map[string]int, len(CategoryOrder))
	for i, c := range CategoryOrder {
		categoryRank[c] = i
	}
	fieldRank := make(map[string]int, len(FieldDefs))
	for i, d := range FieldDefs {
		fieldRank[d.Path] = i
	}
	sort.SliceStable(changes, func(i, j int) bool {
		ci, cj := categoryRank[changes[i].Category], categoryRank[changes[j].Category]
		if ci != cj {
			return ci < cj
		}
		return fieldRank[changes[i].Path] < fieldRank[changes[j].Path]
	})
}

// corruptRoots 把带下标的损坏路径归并到契约字段路径。
func corruptRoots(rec SnapshotRecord) map[string]bool {
	roots := map[string]bool{}
	for _, issue := range rec.Issues {
		p := issue.Path
		for _, def := range FieldDefs {
			if p == def.Path || strings.HasPrefix(p, def.Path+".") || strings.HasPrefix(p, def.Path+"[") {
				roots[def.Path] = true
				break
			}
		}
	}
	return roots
}
