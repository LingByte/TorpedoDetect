// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WorkPoolOptions configures the managed work pool.
type WorkPoolOptions struct {
	Workers      int
	QueueSize    int         // ready queue hard cap
	OverflowSize int         // used when Admit=overflow; 0 = same as QueueSize
	Admit        AdmitPolicy // reject | block | overflow
	PoolQueue    int         // underlying goroutine pool task buffer
}

func (o WorkPoolOptions) withDefaults() WorkPoolOptions {
	if o.Workers < 1 {
		o.Workers = 1
	}
	if o.QueueSize < 1 {
		o.QueueSize = 32
	}
	if o.OverflowSize < 1 {
		o.OverflowSize = o.QueueSize
	}
	o.Admit = o.Admit.normalize()
	if o.PoolQueue < 1 {
		o.PoolQueue = o.Workers
	}
	return o
}

// WorkPoolStats summarizes queue + worker state.
type WorkPoolStats struct {
	ReadyLen     int
	ReadyCap     int
	OverflowLen  int
	OverflowCap  int
	Running      int
	PausedJobs   int
	PausedAll    bool
	Admit        AdmitPolicy
	Pool         PoolStats
}

// WorkPool is a complete work pool: admission strategies, persistence hooks,
// pause/resume, queue position, and per-task logs. Execution runs on Pool.
type WorkPool struct {
	opts    WorkPoolOptions
	db      *gorm.DB
	handler TaskHandler
	exec    *Pool

	mu        sync.Mutex
	cond      *sync.Cond
	ready     []*Job
	overflow  []*Job
	paused    map[string]*Job
	running   map[string]*Job
	known     map[string]*Job // all seen jobs (incl. terminal) for Get when db is nil
	cancels   map[string]context.CancelFunc
	seq       int64
	pausedAll bool
	started   bool
	closed    bool

	dispatchCancel context.CancelFunc
	dispatchWG     sync.WaitGroup
}

// NewWorkPool builds a work pool. db may be nil (no persistence). handler may be nil.
func NewWorkPool(opts WorkPoolOptions, db *gorm.DB, handler TaskHandler) *WorkPool {
	opts = opts.withDefaults()
	if handler == nil {
		handler = func(context.Context, *Job, TaskLogger) error { return ErrNotImplemented }
	}
	wp := &WorkPool{
		opts:    opts,
		db:      db,
		handler: handler,
		exec: NewPool(PoolOptions{
			Size:      opts.Workers,
			QueueSize: opts.PoolQueue,
		}),
		paused:  make(map[string]*Job),
		running: make(map[string]*Job),
		known:   make(map[string]*Job),
		cancels: make(map[string]context.CancelFunc),
	}
	wp.cond = sync.NewCond(&wp.mu)
	return wp
}

func (w *WorkPool) rememberLocked(job *Job) {
	if job == nil || job.ID == "" {
		return
	}
	cp := *job
	if cp.Meta != nil {
		m := make(map[string]string, len(cp.Meta))
		for k, v := range cp.Meta {
			m[k] = v
		}
		cp.Meta = m
	}
	w.known[job.ID] = &cp
}

// Start recovers non-terminal jobs from the store and begins dispatch.
func (w *WorkPool) Start(ctx context.Context) error {
	w.mu.Lock()
	if w.started || w.closed {
		w.mu.Unlock()
		return nil
	}
	w.started = true
	w.mu.Unlock()

	if err := w.recover(ctx); err != nil {
		return err
	}
	w.exec.Start()

	runCtx, cancel := context.WithCancel(ctx)
	w.mu.Lock()
	w.dispatchCancel = cancel
	w.mu.Unlock()

	go func() {
		<-runCtx.Done()
		w.cond.Broadcast()
	}()

	w.dispatchWG.Add(1)
	go func() {
		defer w.dispatchWG.Done()
		w.dispatch(runCtx)
	}()
	return nil
}

func (w *WorkPool) recover(ctx context.Context) error {
	jobs, err := listJobsDB(w.db, JobQueued, JobRunning, JobPaused, JobPending)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range jobs {
		j := jobs[i]
		cp := j
		switch cp.Status {
		case JobRunning:
			// Interrupted mid-flight → re-queue.
			cp.Status = JobQueued
			cp.UpdatedAt = time.Now()
			w.insertReadyLocked(&cp)
			w.rememberLocked(&cp)
			_ = saveJobDB(w.db, &cp)
		case JobPaused:
			w.paused[cp.ID] = &cp
			w.rememberLocked(&cp)
		case JobPending, JobQueued:
			cp.Status = JobQueued
			w.insertReadyLocked(&cp)
			w.rememberLocked(&cp)
		}
	}
	return nil
}

// Stop cancels dispatch, rejects blockers, and stops the goroutine pool.
func (w *WorkPool) Stop(ctx context.Context) error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	cancel := w.dispatchCancel
	w.dispatchCancel = nil
	w.cond.Broadcast()
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	w.dispatchWG.Wait()
	return w.exec.Stop(ctx)
}

// Submit admits a job according to AdmitPolicy. Returns the job id.
func (w *WorkPool) Submit(ctx context.Context, job Job) (string, error) {
	w.prepare(&job)
	id := job.ID

	_ = saveJobDB(w.db, &job)

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		job.Status = JobRejected
		job.Err = ErrPoolClosed.Error()
		_ = saveJobDB(w.db, &job)
		return id, ErrPoolClosed
	}
	if !w.started {
		w.mu.Unlock()
		job.Status = JobRejected
		job.Err = ErrPoolNotStarted.Error()
		_ = saveJobDB(w.db, &job)
		return id, ErrPoolNotStarted
	}

	for {
		if w.closed {
			w.mu.Unlock()
			return id, ErrPoolClosed
		}
		if len(w.ready) < w.opts.QueueSize {
			job.Status = JobQueued
			job.UpdatedAt = time.Now()
			w.insertReadyLocked(&job)
			w.cond.Signal()
			w.mu.Unlock()
			_ = saveJobDB(w.db, &job)
			_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogInfo, Message: "queued", At: time.Now()})
			return id, nil
		}

		switch w.opts.Admit {
		case AdmitBlock:
			done := make(chan struct{})
			go func() {
				select {
				case <-ctx.Done():
					w.cond.Broadcast()
				case <-done:
				}
			}()
			for len(w.ready) >= w.opts.QueueSize && !w.closed {
				if err := ctx.Err(); err != nil {
					close(done)
					w.mu.Unlock()
					job.Status = JobRejected
					job.Err = err.Error()
					_ = saveJobDB(w.db, &job)
					return id, err
				}
				w.cond.Wait()
			}
			close(done)
			if w.closed {
				w.mu.Unlock()
				return id, ErrPoolClosed
			}
			continue // re-check capacity

		case AdmitOverflow:
			if len(w.overflow) >= w.opts.OverflowSize {
				w.mu.Unlock()
				job.Status = JobRejected
				job.Err = ErrOverflowFull.Error()
				job.Finished = time.Now()
				job.UpdatedAt = job.Finished
				_ = saveJobDB(w.db, &job)
				return id, ErrOverflowFull
			}
			job.Status = JobQueued
			job.UpdatedAt = time.Now()
			w.insertOverflowLocked(&job)
			w.mu.Unlock()
			_ = saveJobDB(w.db, &job)
			_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogInfo, Message: "queued_overflow", At: time.Now()})
			return id, nil

		default: // AdmitReject
			w.mu.Unlock()
			job.Status = JobRejected
			job.Err = ErrQueueFull.Error()
			job.Finished = time.Now()
			job.UpdatedAt = job.Finished
			_ = saveJobDB(w.db, &job)
			return id, ErrQueueFull
		}
	}
}

func (w *WorkPool) prepare(job *Job) {
	if job.ID == "" {
		job.ID = uuid.NewString()
	}
	if job.Meta == nil {
		job.Meta = map[string]string{}
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now()
	}
	job.UpdatedAt = time.Now()
	job.Status = JobPending
	w.mu.Lock()
	w.seq++
	job.seq = w.seq
	w.rememberLocked(job)
	w.mu.Unlock()
}

func (w *WorkPool) insertReadyLocked(job *Job) {
	w.ready = insertByPriority(w.ready, job)
}

func (w *WorkPool) insertOverflowLocked(job *Job) {
	w.overflow = insertByPriority(w.overflow, job)
}

func insertByPriority(list []*Job, job *Job) []*Job {
	cp := *job
	item := &cp
	for i, other := range list {
		if job.Priority > other.Priority || (job.Priority == other.Priority && job.seq < other.seq) {
			list = append(list, nil)
			copy(list[i+1:], list[i:])
			list[i] = item
			return list
		}
	}
	return append(list, item)
}

func (w *WorkPool) dispatch(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		job, jobCtx := w.pick(ctx)
		if job == nil {
			return
		}
		j := job
		err := w.exec.SubmitWait(ctx, func() {
			w.run(jobCtx, j)
		})
		if err != nil {
			// Shutdown — re-queue so Recover can pick up, or mark cancelled.
			w.mu.Lock()
			if w.closed {
				j.Status = JobCancelled
				j.Err = err.Error()
				j.Finished = time.Now()
				j.UpdatedAt = j.Finished
				delete(w.running, j.ID)
				w.mu.Unlock()
				_ = saveJobDB(w.db, j)
				return
			}
			j.Status = JobQueued
			w.insertReadyLocked(j)
			w.mu.Unlock()
			_ = saveJobDB(w.db, j)
			return
		}
	}
}

func (w *WorkPool) pick(ctx context.Context) (*Job, context.Context) {
	w.mu.Lock()
	for {
		if w.closed {
			w.mu.Unlock()
			return nil, nil
		}
		if err := ctx.Err(); err != nil {
			w.mu.Unlock()
			return nil, nil
		}
		if w.pausedAll || len(w.ready) == 0 {
			if ctx.Err() != nil {
				w.mu.Unlock()
				return nil, nil
			}
			w.cond.Wait()
			continue
		}
		job := w.ready[0]
		w.ready = w.ready[1:]
		job.Status = JobRunning
		job.StartedAt = time.Now()
		job.UpdatedAt = job.StartedAt
		job.Attempts++
		w.running[job.ID] = job
		w.rememberLocked(job)
		jobCtx, cancel := context.WithCancel(context.Background())
		w.cancels[job.ID] = cancel
		w.mu.Unlock()
		_ = saveJobDB(w.db, job)
		return job, jobCtx
	}
}

func (w *WorkPool) run(ctx context.Context, job *Job) {
	defer func() {
		w.mu.Lock()
		if cancel, ok := w.cancels[job.ID]; ok {
			delete(w.cancels, job.ID)
			cancel()
		}
		w.mu.Unlock()
	}()

	log := newDBTaskLogger(ctx, w.db, job.ID)
	log.Info("start", "attempt", itoa(job.Attempts), "target", job.Target)

	err := w.handler(ctx, job, log)
	cancelled := errors.Is(err, context.Canceled) || (job.Meta != nil && job.Meta["cancel_requested"] == "1" && ctx.Err() != nil)

	w.mu.Lock()
	delete(w.running, job.ID)
	if cancelled {
		job.Status = JobCancelled
		job.Err = "cancelled"
		job.Finished = time.Now()
		job.UpdatedAt = job.Finished
		w.rememberLocked(job)
		w.promoteOverflowLocked()
		w.cond.Broadcast()
		w.mu.Unlock()
		_ = saveJobDB(w.db, job)
		log.Warn("cancelled")
		return
	}
	if err != nil {
		max := job.MaxTries
		if max < 1 {
			max = 1
		}
		if job.Attempts < max && !w.closed {
			log.Warn("retry", "err", err.Error())
			job.Status = JobQueued
			job.Err = err.Error()
			job.UpdatedAt = time.Now()
			w.insertReadyLocked(job)
			w.rememberLocked(job)
			w.promoteOverflowLocked()
			w.cond.Signal()
			w.mu.Unlock()
			_ = saveJobDB(w.db, job)
			return
		}
		job.Status = JobFailed
		job.Err = err.Error()
		log.Error("failed", "err", err.Error())
	} else {
		job.Status = JobDone
		job.Err = ""
		log.Info("done")
	}
	job.Finished = time.Now()
	job.UpdatedAt = job.Finished
	w.rememberLocked(job)
	w.promoteOverflowLocked()
	w.cond.Broadcast()
	w.mu.Unlock()
	_ = saveJobDB(w.db, job)
}

func (w *WorkPool) promoteOverflowLocked() {
	for len(w.ready) < w.opts.QueueSize && len(w.overflow) > 0 {
		j := w.overflow[0]
		w.overflow = w.overflow[1:]
		w.insertReadyLocked(j)
		_ = appendLogDB(w.db, TaskLog{
			JobID: j.ID, Level: LogInfo, Message: "promoted_from_overflow", At: time.Now(),
		})
	}
}

// Pause holds a queued/overflow job. Running jobs are marked paused after finish is not supported;
// use Cancel for running, or PauseAll to stop dispatch.
func (w *WorkPool) Pause(ctx context.Context, id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if j, ok := w.running[id]; ok {
		_ = j
		return ErrTaskNotPausable
	}
	if j := removeJobByID(&w.ready, id); j != nil {
		j.Status = JobPaused
		j.UpdatedAt = time.Now()
		w.paused[id] = j
		_ = saveJobDB(w.db, j)
		_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogInfo, Message: "paused", At: time.Now()})
		w.cond.Broadcast()
		return nil
	}
	if j := removeJobByID(&w.overflow, id); j != nil {
		j.Status = JobPaused
		j.UpdatedAt = time.Now()
		w.paused[id] = j
		_ = saveJobDB(w.db, j)
		_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogInfo, Message: "paused", At: time.Now()})
		return nil
	}
	if j, ok := w.paused[id]; ok {
		_ = j
		return nil
	}
	return ErrTaskNotFound
}

// Resume moves a paused job back to the ready queue (or overflow if ready is full).
func (w *WorkPool) Resume(ctx context.Context, id string) error {
	w.mu.Lock()
	j, ok := w.paused[id]
	if !ok {
		w.mu.Unlock()
		return ErrTaskNotResumable
	}
	delete(w.paused, id)
	j.Status = JobQueued
	j.UpdatedAt = time.Now()
	if len(w.ready) < w.opts.QueueSize {
		w.insertReadyLocked(j)
	} else if w.opts.Admit == AdmitOverflow && len(w.overflow) < w.opts.OverflowSize {
		w.insertOverflowLocked(j)
	} else {
		w.paused[id] = j
		j.Status = JobPaused
		w.mu.Unlock()
		return ErrQueueFull
	}
	w.cond.Signal()
	w.mu.Unlock()
	_ = saveJobDB(w.db, j)
	_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogInfo, Message: "resumed", At: time.Now()})
	return nil
}

// PauseAll stops dispatching new jobs; in-flight keep running.
func (w *WorkPool) PauseAll() {
	w.mu.Lock()
	w.pausedAll = true
	w.mu.Unlock()
}

// ResumeAll resumes dispatch.
func (w *WorkPool) ResumeAll() {
	w.mu.Lock()
	w.pausedAll = false
	w.cond.Broadcast()
	w.mu.Unlock()
}

// Cancel removes a job from ready/overflow/paused, or marks running as cancelled after handler returns
// by setting Err — for running we best-effort mark cancelled in store and leave handler to finish.
func (w *WorkPool) Cancel(ctx context.Context, id string) error {
	w.mu.Lock()
	if j := removeJobByID(&w.ready, id); j != nil {
		j.Status = JobCancelled
		j.Finished = time.Now()
		j.UpdatedAt = j.Finished
		w.rememberLocked(j)
		w.promoteOverflowLocked()
		w.cond.Broadcast()
		w.mu.Unlock()
		_ = saveJobDB(w.db, j)
		_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogWarn, Message: "cancelled", At: time.Now()})
		return nil
	}
	if j := removeJobByID(&w.overflow, id); j != nil {
		j.Status = JobCancelled
		j.Finished = time.Now()
		j.UpdatedAt = j.Finished
		w.rememberLocked(j)
		w.mu.Unlock()
		_ = saveJobDB(w.db, j)
		_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogWarn, Message: "cancelled", At: time.Now()})
		return nil
	}
	if j, ok := w.paused[id]; ok {
		delete(w.paused, id)
		j.Status = JobCancelled
		j.Finished = time.Now()
		j.UpdatedAt = j.Finished
		w.rememberLocked(j)
		w.mu.Unlock()
		_ = saveJobDB(w.db, j)
		_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogWarn, Message: "cancelled", At: time.Now()})
		return nil
	}
	if j, ok := w.running[id]; ok {
		if j.Meta == nil {
			j.Meta = map[string]string{}
		}
		j.Meta["cancel_requested"] = "1"
		cancel := w.cancels[id]
		w.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		_ = appendLogDB(w.db, TaskLog{JobID: id, Level: LogWarn, Message: "cancel_requested", At: time.Now()})
		return nil
	}
	w.mu.Unlock()
	return ErrTaskNotFound
}

// Get returns a job view including queue position.
func (w *WorkPool) Get(ctx context.Context, id string) (*JobView, error) {
	w.mu.Lock()
	ahead := -1
	var snap *Job
	for i, j := range w.ready {
		if j.ID == id {
			ahead = i
			cp := *j
			snap = &cp
			break
		}
	}
	if snap == nil {
		for _, j := range w.overflow {
			if j.ID == id {
				cp := *j
				snap = &cp
				ahead = len(w.ready) // all ready are ahead of overflow
				break
			}
		}
	}
	if snap == nil {
		if j, ok := w.paused[id]; ok {
			cp := *j
			snap = &cp
		}
	}
	if snap == nil {
		if j, ok := w.running[id]; ok {
			cp := *j
			snap = &cp
			ahead = 0
		}
	}
	if snap == nil {
		if j, ok := w.known[id]; ok {
			cp := *j
			snap = &cp
		}
	}
	w.mu.Unlock()

	if snap == nil {
		j, err := getJobDB(w.db, id)
		if err != nil {
			return nil, err
		}
		return &JobView{Job: *j, Ahead: -1}, nil
	}
	return &JobView{Job: *snap, Ahead: ahead}, nil
}

// Position returns how many ready jobs are ahead of id (-1 if not queued).
func (w *WorkPool) Position(ctx context.Context, id string) (int, error) {
	v, err := w.Get(ctx, id)
	if err != nil {
		return -1, err
	}
	return v.Ahead, nil
}

// Logs returns execution logs for a job.
func (w *WorkPool) Logs(ctx context.Context, id string, limit int) ([]TaskLog, error) {
	if w.db != nil {
		if _, err := getJobDB(w.db, id); err != nil {
			return nil, err
		}
	}
	return listLogsDB(w.db, id, limit)
}

// Stats returns work-pool + goroutine-pool stats.
func (w *WorkPool) Stats() WorkPoolStats {
	w.mu.Lock()
	defer w.mu.Unlock()
	return WorkPoolStats{
		ReadyLen:    len(w.ready),
		ReadyCap:    w.opts.QueueSize,
		OverflowLen: len(w.overflow),
		OverflowCap: w.opts.OverflowSize,
		Running:     len(w.running),
		PausedJobs:  len(w.paused),
		PausedAll:   w.pausedAll,
		Admit:       w.opts.Admit,
		Pool:        w.exec.Stats(),
	}
}

// EnsureWorkers / Resize proxy to the goroutine pool.
func (w *WorkPool) EnsureWorkers(n int) { w.exec.EnsureWorkers(n) }
func (w *WorkPool) Resize(n int)        { w.exec.Resize(n) }

func removeJobByID(list *[]*Job, id string) *Job {
	for i, j := range *list {
		if j.ID == id {
			*list = append((*list)[:i], (*list)[i+1:]...)
			return j
		}
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
