package snapcmp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// 任务状态常量。
const (
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunCanceled  = "canceled"
	RunConflict  = "conflict"
	RunFailed    = "failed"
)

// ErrRunNotFound 表示任务 ID 不存在。
var ErrRunNotFound = errors.New("对比任务不存在")

// VersionConflictError 表示重新执行时基线版本与服务端当前版本不一致。
type VersionConflictError struct {
	Base    string `json:"baseVersion"`
	Current string `json:"currentVersion"`
}

func (e *VersionConflictError) Error() string {
	return fmt.Sprintf("版本已变化：基线 %s，当前 %s", e.Base, e.Current)
}

// RunDTO 是任务对外的只读视图。
type RunDTO struct {
	ID          string      `json:"id"`
	BaseVersion string      `json:"baseVersion"`
	Version     string      `json:"version,omitempty"`
	Status      string      `json:"status"`
	Stage       string      `json:"stage"`
	Progress    int         `json:"progress"`
	Result      *DiffResult `json:"result,omitempty"`
	Error       string      `json:"error,omitempty"`
}

// Run 是一次可取消的联调对比执行。
type Run struct {
	mu          sync.Mutex
	id          string
	baseVersion string
	version     string
	status      string
	stage       string
	progress    int
	result      *DiffResult
	errMsg      string
	cancel      context.CancelFunc
	done        chan struct{}
}

// DTO 返回任务当前快照。
func (r *Run) DTO() RunDTO {
	r.mu.Lock()
	defer r.mu.Unlock()
	return RunDTO{
		ID: r.id, BaseVersion: r.baseVersion, Version: r.version,
		Status: r.status, Stage: r.stage, Progress: r.progress,
		Result: r.result, Error: r.errMsg,
	}
}

func (r *Run) set(status, stage string, progress int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status, r.stage, r.progress = status, stage, progress
}

func (r *Run) finish(status string, result *DiffResult, errMsg string) {
	r.mu.Lock()
	r.status, r.result, r.errMsg = status, result, errMsg
	r.progress = 100
	r.mu.Unlock()
	close(r.done)
}

// Done 在任务结束（成功/取消/失败/冲突）后关闭。
func (r *Run) Done() <-chan struct{} { return r.done }

// Service 是 Go 响应服务的领域核心：固定测试响应、版本号与对比任务表。
type Service struct {
	mu             sync.Mutex
	versionCounter int
	currentVersion string
	fixtureBytes   []byte
	runs           map[string]*Run
	runSeq         int64
	StageDelay     time.Duration
}

// NewService 创建服务并预序列化固定测试响应（字节内容此后不变）。
func NewService() *Service {
	doc := FixedTestResponse()
	data, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return &Service{
		versionCounter: 1,
		currentVersion: FixtureVersion,
		fixtureBytes:   data,
		runs:           map[string]*Run{},
		StageDelay:     120 * time.Millisecond,
	}
}

// FixtureBytes 返回固定测试响应的原始 JSON 字节，重复调用内容完全一致。
func (s *Service) FixtureBytes() []byte { return s.fixtureBytes }

// FixturePair 返回固定响应里的一对快照记录。
func FixturePair() (SnapshotRecord, SnapshotRecord) {
	doc := FixedTestResponse()
	list := doc["snapshots"].([]SnapshotRecord)
	return list[0], list[1]
}

// CurrentVersion 返回服务端当前版本。
func (s *Service) CurrentVersion() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.currentVersion
}

// CheckBaseVersion 确认客户端持有的基线版本没有变化；空基线表示不做守卫。
func (s *Service) CheckBaseVersion(base string) error {
	if base == "" {
		return nil
	}
	s.mu.Lock()
	current := s.currentVersion
	s.mu.Unlock()
	if base != current {
		return &VersionConflictError{Base: base, Current: current}
	}
	return nil
}

// BumpVersion 推进版本（联调控制用，模拟后端资源发生变化）。
func (s *Service) BumpVersion() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versionCounter++
	s.currentVersion = fmt.Sprintf("snapcmp-fixture-v%d", s.versionCounter)
	return s.currentVersion
}

// ResetVersion 把版本重置回初始固定版本。
func (s *Service) ResetVersion() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versionCounter = 1
	s.currentVersion = FixtureVersion
	return s.currentVersion
}

// CompareNow 做一次同步对比，执行前先确认基线版本。
func (s *Service) CompareNow(baseVersion string) (*DiffResult, string, error) {
	if err := s.CheckBaseVersion(baseVersion); err != nil {
		return nil, s.CurrentVersion(), err
	}
	base, head := FixturePair()
	result := DiffRecords(base, head)
	return &result, s.CurrentVersion(), nil
}

// CreateRun 创建并启动一个可独立取消的对比任务；创建时先做版本确认。
func (s *Service) CreateRun(baseVersion string) (*Run, error) {
	if err := s.CheckBaseVersion(baseVersion); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.runSeq++
	run := &Run{
		id:          fmt.Sprintf("run-%d", s.runSeq),
		baseVersion: baseVersion,
		version:     s.currentVersion,
		status:      RunRunning,
		stage:       "排队中",
		done:        make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	run.cancel = cancel
	s.runs[run.id] = run
	delay := s.StageDelay
	s.mu.Unlock()

	go s.executeRun(ctx, run, delay)
	return run, nil
}

// GetRun 按 ID 取任务。
func (s *Service) GetRun(id string) (*Run, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.runs[id]
	return r, ok
}

// CancelRun 独立取消指定任务，不影响其他任务或快照选择。
func (s *Service) CancelRun(id string) error {
	s.mu.Lock()
	r, ok := s.runs[id]
	s.mu.Unlock()
	if !ok {
		return ErrRunNotFound
	}
	r.mu.Lock()
	running := r.status == RunRunning
	r.mu.Unlock()
	if running {
		r.cancel()
	}
	return nil
}

func (s *Service) executeRun(ctx context.Context, run *Run, delay time.Duration) {
	steps := []struct {
		stage    string
		progress int
	}{
		{"确认版本没有变化", 15},
		{"读取同一测试响应", 40},
		{"逐字段校验快照", 65},
		{"计算两次快照差异", 90},
	}
	for _, step := range steps {
		run.set(RunRunning, step.stage, step.progress)
		if err := waitCtx(ctx, delay); err != nil {
			run.finish(RunCanceled, nil, "任务已被独立取消")
			return
		}
	}

	// 执行到差异计算前再确认一次版本，版本在运行期间变化则判冲突。
	if err := s.CheckBaseVersion(run.baseVersion); err != nil {
		vc := err.(*VersionConflictError)
		run.mu.Lock()
		run.version = vc.Current
		run.mu.Unlock()
		run.finish(RunConflict, nil, err.Error())
		return
	}
	base, head := FixturePair()
	result := DiffRecords(base, head)
	run.mu.Lock()
	run.version = s.CurrentVersion()
	run.mu.Unlock()
	run.finish(RunSucceeded, &result, "")
}

// waitCtx 可被 context 取消打断的等待。
func waitCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
