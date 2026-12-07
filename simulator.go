package langswitch

import (
	"context"
	"errors"
	"time"
)

// Simulator 是语言资源接口的模拟器，用于生成可核对的边界数据。
// 可按语言配置延迟、失败与残缺资源，并感知请求取消。
type Simulator struct {
	Latency   map[string]time.Duration // 每种语言的模拟网络延迟
	FailLangs map[string]bool          // 加载必定失败的语言
	Partial   map[string]bool          // 返回残缺资源（缺动态提示）的语言
	Stubborn  map[string]bool          // 忽略取消、迟到仍返回结果的语言（模拟旧模块）
	catalog   map[string]*Bundle
}

func NewSimulator() *Simulator {
	return &Simulator{
		Latency:   map[string]time.Duration{},
		FailLangs: map[string]bool{},
		Partial:   map[string]bool{},
		Stubborn:  map[string]bool{},
		catalog: map[string]*Bundle{
			"zh": fullBundle("zh", "运行时语言切换", "姓名", "邮箱", "正在加载…", "已保存"),
			"en": fullBundle("en", "Runtime Language Switch", "Name", "Email", "Loading…", "Saved"),
			"ja": fullBundle("ja", "実行時言語切替", "名前", "メール", "読み込み中…", "保存済み"),
			"fr": fullBundle("fr", "Changement de langue", "Nom", "E-mail", "Chargement…", "Enregistré"),
		},
	}
}

func fullBundle(lang, title, name, email, loading, saved string) *Bundle {
	return &Bundle{
		Lang:   lang,
		Title:  title,
		Labels: map[string]string{"form.name": name, "form.email": email},
		Hints:  map[string]string{"hint.loading": loading, "hint.saved": saved},
	}
}

// Load 模拟一次资源接口调用：尊重 ctx 取消，按配置注入延迟、失败与残缺数据。
func (s *Simulator) Load(ctx context.Context, lang string) (*Bundle, error) {
	if d := s.Latency[lang]; d > 0 {
		if s.Stubborn[lang] {
			time.Sleep(d) // 旧模块不响应取消，迟到仍交付结果
		} else {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(d):
			}
		}
	}
	if err := ctx.Err(); err != nil && !s.Stubborn[lang] {
		return nil, err
	}
	if s.FailLangs[lang] {
		return nil, errors.New("simulated fetch failure for " + lang)
	}
	base, ok := s.catalog[lang]
	if !ok {
		return nil, errors.New("unknown language " + lang)
	}
	b := *base // 拷贝，避免共享可变状态
	if s.Partial[lang] {
		b.Hints = map[string]string{"hint.loading": b.Hints["hint.loading"]} // 缺 hint.saved
	}
	return &b, nil
}
