package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Engine performs preview, apply and undo of batch key renames.
type Engine struct {
	Store *Store
}

func NewEngine(store *Store) *Engine {
	return &Engine{Store: store}
}

// matchesScope reports whether a key belongs to the requested object/filter.
func matchesScope(key, object, filter string) bool {
	if object != "" && !strings.HasPrefix(key, object+".") && key != object {
		return false
	}
	if filter != "" && !strings.Contains(key, filter) {
		return false
	}
	return true
}

// Preview analyzes every requested pair against the current workspace.
func (e *Engine) Preview(req RenameRequest) (*PreviewResponse, error) {
	locales, err := e.Store.ListLocaleFiles()
	if err != nil {
		return nil, err
	}
	templates, err := e.Store.ListTemplates()
	if err != nil {
		return nil, err
	}

	resp := &PreviewResponse{Object: req.Object, Filter: req.Filter, CanApply: true}
	seenNew := map[string]string{} // newKey -> first oldKey

	for _, pair := range req.Pairs {
		report := PairReport{OldKey: pair.OldKey, NewKey: pair.NewKey, Status: "ok"}

		if pair.OldKey == "" || pair.NewKey == "" {
			report.Status = "missing"
			report.Detail = "旧键或新键为空"
		} else if pair.OldKey == pair.NewKey {
			report.Status = "duplicate"
			report.Detail = "新旧键相同，不构成重命名"
		} else if !matchesScope(pair.OldKey, req.Object, req.Filter) {
			report.Status = "missing"
			report.Detail = "旧键不在当前对象/筛选范围内"
		}

		if report.Status == "ok" {
			for _, lf := range locales {
				if v, ok := lf.Entries[pair.OldKey]; ok {
					report.Locales = append(report.Locales, LocaleHit{File: lf.Name, Value: v})
				}
			}
			report.References = e.Store.FindReferences(templates, pair.OldKey)

			switch {
			case len(report.Locales) == 0 && len(report.References) == 0:
				report.Status = "missing"
				report.Detail = "所有语言文件与模板中均未找到旧键"
				for _, lf := range locales {
					if _, exists := lf.Entries[pair.NewKey]; exists {
						report.Detail = "旧键不存在且新键已存在；新增同义键不会被自动当作重命名"
						break
					}
				}
			case len(report.Locales) == 0:
				report.Status = "missing"
				report.Detail = "语言文件中缺少旧键（仅模板引用）"
			case len(report.References) == 0:
				report.Status = "missing"
				report.Detail = "模板中缺少旧键引用（仅语言文件）"
			}
		}

		if report.Status == "ok" {
			for _, lf := range locales {
				if _, exists := lf.Entries[pair.NewKey]; exists {
					report.Status = "conflict"
					report.Detail = fmt.Sprintf("新键已存在于 %s", lf.Name)
					break
				}
			}
		}
		if report.Status == "ok" {
			if firstOld, dup := seenNew[pair.NewKey]; dup {
				report.Status = "duplicate"
				report.Detail = fmt.Sprintf("新键与 %s 的目标键重复", firstOld)
			} else {
				seenNew[pair.NewKey] = pair.OldKey
			}
		}

		switch report.Status {
		case "conflict":
			resp.Conflicts = append(resp.Conflicts, pair.OldKey)
		case "duplicate":
			resp.Duplicates = append(resp.Duplicates, pair.OldKey)
		case "missing":
			resp.Missing = append(resp.Missing, pair.OldKey)
		}
		resp.Pairs = append(resp.Pairs, report)
	}
	return resp, nil
}

// snapshot captures raw file bytes so apply can roll back and undo can restore.
type snapshot struct {
	Files map[string][]byte
}

func (e *Engine) takeSnapshot(paths []string) (*snapshot, error) {
	snap := &snapshot{Files: map[string][]byte{}}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		snap.Files[p] = raw
	}
	return snap, nil
}

func (e *Engine) restore(snap *snapshot) []string {
	var restored []string
	for p, raw := range snap.Files {
		if err := os.WriteFile(p, raw, 0o644); err == nil {
			restored = append(restored, p)
		}
	}
	sort.Strings(restored)
	return restored
}

// failOn simulates a partial failure after N files for the partial-failure scenario.
var failAfterFiles = -1

// Apply renames all pairs transactionally: any failure rolls every file back.
func (e *Engine) Apply(req RenameRequest, confirmed []string) (*ApplyResponse, *snapshot, error) {
	preview, err := e.Preview(req)
	if err != nil {
		return nil, nil, err
	}
	confirmedSet := map[string]bool{}
	for _, k := range confirmed {
		confirmedSet[k] = true
	}
	for _, p := range preview.Pairs {
		if p.Status == "conflict" && !confirmedSet[p.OldKey] {
			return &ApplyResponse{
				Applied: false,
				Message: fmt.Sprintf("冲突键 %s 未逐项确认，已中止", p.OldKey),
			}, nil, nil
		}
		if p.Status == "duplicate" || p.Status == "missing" {
			return &ApplyResponse{
				Applied: false,
				Failed:  []string{p.OldKey},
				Message: fmt.Sprintf("键 %s 状态为 %s，已中止，未做任何修改", p.OldKey, p.Status),
			}, nil, nil
		}
	}

	locales, err := e.Store.ListLocaleFiles()
	if err != nil {
		return nil, nil, err
	}
	templates, err := e.Store.ListTemplates()
	if err != nil {
		return nil, nil, err
	}

	var paths []string
	for _, lf := range locales {
		paths = append(paths, lf.Path)
	}
	for _, tf := range templates {
		paths = append(paths, tf.Path)
	}
	snap, err := e.takeSnapshot(paths)
	if err != nil {
		return nil, nil, err
	}

	resp := &ApplyResponse{Applied: true}
	filesWritten := 0
	writeFile := func(path string, write func() error) error {
		if failAfterFiles >= 0 && filesWritten >= failAfterFiles {
			return fmt.Errorf("模拟写入失败: %s", path)
		}
		if err := write(); err != nil {
			return err
		}
		filesWritten++
		resp.Updated = append(resp.Updated, path)
		return nil
	}

	for _, lf := range locales {
		changed := false
		for _, pair := range req.Pairs {
			if v, ok := lf.Entries[pair.OldKey]; ok {
				delete(lf.Entries, pair.OldKey)
				lf.Entries[pair.NewKey] = v
				changed = true
			}
		}
		if !changed {
			continue
		}
		lfCopy := lf
		if err := writeFile(lf.Path, func() error { return e.Store.WriteLocale(lfCopy) }); err != nil {
			resp.Failed = append(resp.Failed, lf.Path)
			return e.rollback(resp, snap, err), snap, nil
		}
	}

	for _, tf := range templates {
		content := tf.Content
		for _, pair := range req.Pairs {
			content = replaceKeyRefs(content, pair.OldKey, pair.NewKey)
		}
		if content == tf.Content {
			continue
		}
		path, data := tf.Path, content
		if err := writeFile(path, func() error { return os.WriteFile(path, []byte(data), 0o644) }); err != nil {
			resp.Failed = append(resp.Failed, path)
			return e.rollback(resp, snap, err), snap, nil
		}
	}

	resp.Message = fmt.Sprintf("重命名完成，更新 %d 个文件", len(resp.Updated))
	return resp, snap, nil
}

func (e *Engine) rollback(resp *ApplyResponse, snap *snapshot, cause error) *ApplyResponse {
	e.restore(snap)
	resp.Applied = false
	resp.RolledBack = true
	resp.Updated = nil
	resp.Message = fmt.Sprintf("部分失败（%v），已回滚全部文件，不存在新旧键混用", cause)
	return resp
}

// replaceKeyRefs rewrites t('old') / t("old") calls to the new key only.
func replaceKeyRefs(content, oldKey, newKey string) string {
	return templateCallRe.ReplaceAllStringFunc(content, func(call string) string {
		m := templateCallRe.FindStringSubmatch(call)
		if len(m) == 2 && m[1] == oldKey {
			return strings.Replace(call, m[1], newKey, 1)
		}
		return call
	})
}
