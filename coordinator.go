package langswitch

import (
	"context"
	"fmt"
	"sync"
)

// Source 是语言资源的来源对象（由接口模拟器实现）。
type Source interface {
	Load(ctx context.Context, lang string) (*Bundle, error)
}

// Event 记录一次协调决策，作为可核对的执行依据。
type Event struct {
	Seq    int    `json:"seq"`
	Epoch  uint64 `json:"epoch"`
	Action string `json:"action"` // commit / discard-stale / discard-deleted / keep-on-failure / cancel
	Lang   string `json:"lang"`
	Detail string `json:"detail,omitempty"`
}

// View 是渲染层在某个时刻看到的一致快照。
// 切换进行中仍返回上一份完整语言，暂停混合渲染。
type View struct {
	Bundle    *Bundle `json:"bundle"`
	Switching bool    `json:"switching"`
}

// Coordinator 协调运行时语言切换：
//   - 连续切换只提交最后一次语言，未完成请求被取消；
//   - 迟到的旧结果（旧 epoch）不得覆盖新资源；
//   - 加载失败时保留上一份完整语言；
//   - 标题、表单标签、动态提示在同一事务中提交；
//   - 源对象被删除后，展示、保存与执行记录保持一致。
type Coordinator struct {
	mu        sync.Mutex
	sources   map[string]Source
	current   *Bundle // 当前展示的完整语言
	saved     *Bundle // 已持久化的完整语言
	epoch     uint64  // 每次切换递增，用于识别迟到结果
	cancel    context.CancelFunc
	pending   map[uint64]string // epoch -> sourceID，用于源删除后的迟到判定
	switching bool
	events    []Event
	seq       int
}

func NewCoordinator() *Coordinator {
	return &Coordinator{
		sources: make(map[string]Source),
		pending: make(map[uint64]string),
	}
}

// RegisterSource 注册一个资源来源对象。
func (c *Coordinator) RegisterSource(id string, src Source) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sources[id] = src
}

// DeleteSource 删除来源对象。引用该来源的在途请求结果将被丢弃，
// 展示与保存状态保持上一份完整语言，三者通过执行记录保持吻合。
func (c *Coordinator) DeleteSource(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sources, id)
}

// Switch 发起一次语言切换。返回的 channel 在协调决策完成后收到最终生效的 epoch。
// 若此前有未完成的切换，先取消其请求，保证连续切换只提交最后一次语言。
func (c *Coordinator) Switch(sourceID, lang string) <-chan uint64 {
	done := make(chan uint64, 1)

	c.mu.Lock()
	src, ok := c.sources[sourceID]
	if !ok {
		c.recordLocked(0, "discard-deleted", lang, fmt.Sprintf("source %q not found", sourceID))
		c.mu.Unlock()
		done <- c.epoch
		close(done)
		return done
	}
	if c.cancel != nil {
		c.recordLocked(c.epoch, "cancel", lang, "superseded by newer switch")
		c.cancel() // 取消未完成请求
	}
	c.epoch++
	epoch := c.epoch
	c.pending[epoch] = sourceID
	c.switching = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.mu.Unlock()

	go func() {
		bundle, err := src.Load(ctx, lang)
		c.settle(epoch, sourceID, lang, bundle, err)
		done <- c.currentEpoch()
		close(done)
	}()
	return done
}

// settle 在加载结束后进行协调决策：只有最新 epoch 且来源仍存在时才允许提交。
func (c *Coordinator) settle(epoch uint64, sourceID, lang string, bundle *Bundle, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pending, epoch)

	if epoch != c.epoch {
		c.recordLocked(epoch, "discard-stale", lang, "late result from superseded request")
		return
	}
	if _, alive := c.sources[sourceID]; !alive {
		c.recordLocked(epoch, "discard-deleted", lang, fmt.Sprintf("source %q deleted mid-flight", sourceID))
		c.switching = len(c.pending) > 0
		return
	}
	if err != nil {
		c.recordLocked(epoch, "keep-on-failure", lang, err.Error())
		c.switching = false
		return
	}
	if verr := bundle.Validate(); verr != nil {
		c.recordLocked(epoch, "keep-on-failure", lang, verr.Error())
		c.switching = false
		return
	}
	// 事务提交：展示与保存在同一次状态替换中更新，
	// 标题、表单标签、动态提示随 Bundle 整体切换，不会混语言。
	c.current = bundle
	c.saved = bundle
	c.switching = false
	c.recordLocked(epoch, "commit", lang, "title+labels+hints committed atomically")
}

// Snapshot 返回渲染用一致快照。切换进行中仍返回上一份完整语言，
// 渲染层据此暂停混合渲染，直到新语言整体提交。
func (c *Coordinator) Snapshot() View {
	c.mu.Lock()
	defer c.mu.Unlock()
	return View{Bundle: c.current, Switching: c.switching}
}

// Saved 返回已持久化的完整语言，用于与展示状态核对。
func (c *Coordinator) Saved() *Bundle {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saved
}

// Events 返回协调决策的执行记录（可核对依据）。
func (c *Coordinator) Events() []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Event, len(c.events))
	copy(out, c.events)
	return out
}

func (c *Coordinator) currentEpoch() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.epoch
}

func (c *Coordinator) recordLocked(epoch uint64, action, lang, detail string) {
	c.seq++
	c.events = append(c.events, Event{Seq: c.seq, Epoch: epoch, Action: action, Lang: lang, Detail: detail})
}
