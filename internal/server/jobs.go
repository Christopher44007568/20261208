package server

import (
	"context"
	"sync"
	"time"

	"cspreplay/internal/replay"
	"cspreplay/internal/store"
)

// Job is an in-flight or finished asynchronous replay run.
type Job struct {
	ID        string
	cancel    context.CancelFunc
	done      chan struct{}
	startedAt time.Time
	run       *store.Run
	err       error
}

// Done reports whether the job reached a terminal state.
func (j *Job) Done() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

// Run returns the finalized run once Done is true.
func (j *Job) Run() *store.Run { return j.run }

// JobManager runs replay jobs in goroutines and keeps them observable for
// polling and cancellation.
type JobManager struct {
	mu   sync.Mutex
	jobs map[string]*Job
	eng  *replay.Engine
	st   *store.Store
}

// NewJobManager creates a manager bound to the replay engine and store.
func NewJobManager(st *store.Store, eng *replay.Engine) *JobManager {
	return &JobManager{jobs: map[string]*Job{}, eng: eng, st: st}
}

// Start launches a replay job and returns it immediately.
func (m *JobManager) Start(req replay.Request) *Job {
	id := store.NewID("run")
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{ID: id, cancel: cancel, done: make(chan struct{}), startedAt: time.Now().UTC()}

	m.mu.Lock()
	m.jobs[id] = j
	m.mu.Unlock()

	go func() {
		defer close(j.done)
		run, err := m.eng.Execute(ctx, req, id)
		if err != nil {
			j.err = err
			return
		}
		j.run = run
		if appendErr := m.st.AppendRun(run); appendErr != nil {
			// Persistence failure is surfaced on the run record itself so the
			// UI never treats a failed save as a successful replay.
			run.Status = "failed"
			run.Error = appendErr.Error()
			run.FinishedAt = time.Now().UTC().Format(timestampLayout)
		}
	}()
	return j
}

// Get returns a job by ID.
func (m *JobManager) Get(id string) (*Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	return j, ok
}

// Cancel requests cancellation of a running job. Returns false when the job
// is unknown or already finished.
func (m *JobManager) Cancel(id string) bool {
	m.mu.Lock()
	j, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok || j.Done() {
		return false
	}
	j.cancel()
	return true
}
