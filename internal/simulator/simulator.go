package simulator

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Christopher44007568/20261208/internal/domain"
)

var ErrClosed = errors.New("simulator is closed")

type CompareRequest struct {
	Left            string `json:"left"`
	Right           string `json:"right"`
	ClientRequestID string `json:"clientRequestId"`
	Reason          string `json:"reason"`
}

type CallMeta struct {
	RequestID       string    `json:"requestId"`
	ClientRequestID string    `json:"clientRequestId,omitempty"`
	Sequence        int64     `json:"sequence"`
	Left            string    `json:"left"`
	Right           string    `json:"right"`
	Reason          string    `json:"reason,omitempty"`
	EnqueuedAt      time.Time `json:"enqueuedAt"`
	StartedAt       time.Time `json:"startedAt"`
	CompletedAt     time.Time `json:"completedAt"`
	QueueWaitMs     int64     `json:"queueWaitMs"`
	ProcessingMs    int64     `json:"processingMs"`
	ResponseTimeMs  int64     `json:"responseTimeMs"`
	QueueDepth      int       `json:"queueDepth"`
	Rows            int       `json:"rows"`
	Status          string    `json:"status"`
}

type CompareResponse struct {
	Comparison *domain.Comparison `json:"comparison"`
	Sim        CallMeta           `json:"sim"`
}

type LogEntry struct {
	CallMeta
	Error string `json:"error,omitempty"`
}

type job struct {
	req    CompareRequest
	meta   CallMeta
	result chan jobResult
}

type jobResult struct {
	comparison *domain.Comparison
	err        error
	meta       CallMeta
}

// Simulator owns a single FIFO worker. Every compare call enqueues a job and
// waits for its own result, so concurrent/repeated calls are delivered in call
// order and keep their own timing metadata.
type Simulator struct {
	dataset *domain.Dataset
	latency time.Duration

	queue   chan *job
	stopped chan struct{}
	wg      sync.WaitGroup

	mu  sync.Mutex
	seq int64
	log []LogEntry
}

func New(dataset *domain.Dataset, latency time.Duration) *Simulator {
	if latency <= 0 {
		latency = 40 * time.Millisecond
	}
	s := &Simulator{
		dataset: dataset,
		latency: latency,
		queue:   make(chan *job, 128),
		stopped: make(chan struct{}),
		log:     make([]LogEntry, 0, 64),
	}
	s.wg.Add(1)
	go s.worker()
	return s
}

func (s *Simulator) Close() {
	s.mu.Lock()
	select {
	case <-s.stopped:
		s.mu.Unlock()
		return
	default:
		close(s.stopped)
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Simulator) Compare(ctx context.Context, req CompareRequest) (*CompareResponse, error) {
	job, err := s.enqueue(req)
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case got := <-job.result:
		if got.err != nil {
			return nil, got.err
		}
		return &CompareResponse{Comparison: got.comparison, Sim: got.meta}, nil
	}
}

func (s *Simulator) enqueue(req CompareRequest) (*job, error) {
	s.mu.Lock()
	select {
	case <-s.stopped:
		s.mu.Unlock()
		return nil, ErrClosed
	default:
	}
	s.seq++
	seq := s.seq
	now := time.Now()
	item := &job{
		req: req,
		meta: CallMeta{
			RequestID:       requestID(seq, now),
			ClientRequestID: req.ClientRequestID,
			Sequence:        seq,
			Left:            req.Left,
			Right:           req.Right,
			Reason:          req.Reason,
			EnqueuedAt:      now,
			Status:          "queued",
		},
		result: make(chan jobResult, 1),
	}
	item.meta.QueueDepth = len(s.queue)
	s.mu.Unlock()

	select {
	case s.queue <- item:
		// Close may have won the race after the send. The worker drains
		// queued jobs on shutdown, so never leave a caller waiting forever.
		select {
		case <-s.stopped:
			return nil, ErrClosed
		default:
			return item, nil
		}
	case <-s.stopped:
		return nil, ErrClosed
	}
}

func (s *Simulator) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.stopped:
			s.drain()
			return
		case item := <-s.queue:
			s.execute(item)
		}
	}
}

func (s *Simulator) drain() {
	for {
		select {
		case item := <-s.queue:
			item.result <- jobResult{err: ErrClosed, meta: item.meta}
		default:
			return
		}
	}
}

func (s *Simulator) execute(item *job) {
	started := time.Now()
	item.meta.StartedAt = started
	item.meta.QueueWaitMs = ms(started.Sub(item.meta.EnqueuedAt))
	item.meta.Status = "processing"

	processing := s.processingTime(item.meta.Sequence)
	timer := time.NewTimer(processing)
	<-timer.C

	comparison, err := s.dataset.Compare(item.req.Left, item.req.Right)
	completed := time.Now()
	item.meta.CompletedAt = completed
	item.meta.ProcessingMs = ms(completed.Sub(started))
	item.meta.ResponseTimeMs = ms(completed.Sub(item.meta.EnqueuedAt))
	if comparison != nil {
		item.meta.Rows = len(comparison.Rows)
	}
	if err != nil {
		item.meta.Status = "error"
	} else {
		item.meta.Status = "done"
	}

	s.mu.Lock()
	entry := LogEntry{CallMeta: item.meta}
	if err != nil {
		entry.Error = err.Error()
	}
	s.log = append(s.log, entry)
	if len(s.log) > 200 {
		s.log = append([]LogEntry(nil), s.log[len(s.log)-200:]...)
	}
	s.mu.Unlock()

	item.result <- jobResult{comparison: comparison, err: err, meta: item.meta}
}

func (s *Simulator) processingTime(seq int64) time.Duration {
	base := s.latency
	rows := 0
	for _, v := range []string{"v1", "v2", "v3", "v4"} {
		if version, ok := s.dataset.Version(v); ok {
			rows = len(version.Rows)
			break
		}
	}
	// A deterministic, modest variance makes queue waits observable without
	// making the UI feel sluggish.
	variance := time.Duration((seq%4)*6+int64(rows)) * time.Millisecond
	return base + variance
}

func (s *Simulator) Log() []LogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LogEntry, len(s.log))
	copy(out, s.log)
	return out
}

func (s *Simulator) ResetLog() {
	s.mu.Lock()
	s.log = s.log[:0]
	s.mu.Unlock()
}

func (s *Simulator) Latency() time.Duration { return s.latency }

func ms(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return d.Milliseconds()
}

func requestID(seq int64, at time.Time) string {
	return "sim-" + at.UTC().Format("20060102T150405.000000") + "-" + itoa(seq)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
