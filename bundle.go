package langswitch

import (
	"fmt"
	"strings"
)

// Bundle 是某一语言下一组完整、不可变的界面文案资源。
// 标题、表单标签与动态提示同属一个 Bundle，
// 提交时整体替换，保证三者在同一事务中更新。
type Bundle struct {
	Lang   string            `json:"lang"`
	Title  string            `json:"title"`
	Labels map[string]string `json:"labels"`
	Hints  map[string]string `json:"hints"`
}

// requiredKeys 是界面渲染所依赖的关键文案键，
// 缺失任意一个都视为不完整资源，整个包拒绝提交。
var requiredKeys = []string{"form.name", "form.email", "hint.loading", "hint.saved"}

// Validate 校验资源包完整性：任一必需键缺失则整个包不可用。
func (b *Bundle) Validate() error {
	if b == nil {
		return fmt.Errorf("bundle is nil")
	}
	if b.Lang == "" {
		return fmt.Errorf("bundle missing language tag")
	}
	if b.Title == "" {
		return fmt.Errorf("bundle %q missing title", b.Lang)
	}
	for _, key := range requiredKeys {
		if strings.HasPrefix(key, "form.") {
			if b.Labels[key] == "" {
				return fmt.Errorf("bundle %q missing label %q", b.Lang, key)
			}
			continue
		}
		if b.Hints[key] == "" {
			return fmt.Errorf("bundle %q missing hint %q", b.Lang, key)
		}
	}
	return nil
}
