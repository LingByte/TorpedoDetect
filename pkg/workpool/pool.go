// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/LingByte/TorpedoDetect/pkg/common/idgen"
	"go.uber.org/zap"
)

var (
	// ErrQueueFull 就绪队列已满（仅在 Config.StrictBackpressure 时由 Submit 返回）。
	// 默认策略下满队会进 spill 并返回 nil，通过 EventQueueFull / Stats.Rejected 观察背压。
	ErrQueueFull = errors.New("workpool: queue full")
	// ErrNotStarted 池尚未 Start（StrictSubmit 时由 Submit 返回）。
	ErrNotStarted = errors.New("workpool: not started")
	// ErrAlreadyStarted 重复 Start。
	ErrAlreadyStarted = errors.New("workpool: already started")
	// ErrUnknownKind 未注册 Handler。
	ErrUnknownKind = errors.New("workpool: unknown kind")
	// ErrShuttingDown Stop 过程中拒绝新任务。
	ErrShuttingDown = errors.New("workpool: shutting down")
	// ErrTimeout WaitTimeout 到期。
	ErrTimeout = errors.New("workpool: wait timeout")
	// ErrUnusable 非干净停机后不可再 Start/Submit；请 New 一个新池。
	ErrUnusable = errors.New("workpool: pool unusable after unclean shutdown")
)

const persistRetries = 5

// Pool 可持久化协程池。
type Pool struct {
	cfg Config

	mu       sync.RWMutex
	handlers map[string]Handler

	queue   *waitQueue
	cancel  context.CancelFunc
	rootCtx context.Context
	wg      sync.WaitGroup

	started   atomic.Bool
	stopping  atomic.Bool
	unusable  atomic.Bool
	running   atomic.Int64
	submitted atomic.Int64
	succeeded atomic.Int64
	failed    atomic.Int64
	dead      atomic.Int64
	cancelled atomic.Int64
	resumed   atomic.Int64
	rejected  atomic.Int64

	waitMu  sync.Mutex
	waiters map[string][]chan *Job

	jobMu      sync.Mutex
	jobCancels map[string]context.CancelFunc
}

// New 创建池（未启动）。
func New(cfg Config) (*Pool, error) {
	cfg = cfg.withDefaults()
	if cfg.Overflow != OverflowReject && cfg.Overflow != OverflowBlock {
		return nil, fmt.Errorf("workpool: unknown overflow policy %q", cfg.Overflow)
	}
	p := &Pool{
		cfg:        cfg,
		handlers:   make(map[string]Handler, len(cfg.Handlers)),
		queue:      newWaitQueue(cfg.QueueSize),
		waiters:    make(map[string][]chan *Job),
		jobCancels: make(map[string]context.CancelFunc),
	}
	for k, h := range cfg.Handlers {
		if k == "" || h == nil {
			return nil, errors.New("workpool: empty kind or nil handler")
		}
		p.handlers[k] = h
	}
	return p, nil
}

// Register 动态注册/覆盖 Handler（可在 Start 前后调用）。
func (p *Pool) Register(kind string, h Handler) error {
	if kind == "" || h == nil {
		return errors.New("workpool: empty kind or nil handler")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handlers[kind] = h
	return nil
}

// Start 启动 worker，并按需从 Store 恢复未完成作业。
//
// 生命周期与调用方 ctx 的取消信号解耦（保留 ctx 的 Values）；
// 停机请调用 Stop。请传入进程级 ctx，不要传单次 HTTP 请求 ctx 的超时作为「唯一」生命周期
// ——取消已不会拖垮池子，但 Values 仍会继承。
func (p *Pool) Start(ctx context.Context) error {
	if p.unusable.Load() {
		return ErrUnusable
	}
	if !p.started.CompareAndSwap(false, true) {
		return ErrAlreadyStarted
	}
	p.stopping.Store(false)

	// 脱离父 cancel，避免请求级 ctx 取消导致整池退出。
	base := context.WithoutCancel(ctx)
	root, cancel := context.WithCancel(base)
	p.rootCtx = root
	p.cancel = cancel

	// 先起 worker，再恢复/装载，避免 OverflowBlock 在 Start 线程上死锁。
	for i := 0; i < p.cfg.Workers; i++ {
		p.wg.Add(1)
		go p.worker(root, i)
	}

	if p.cfg.ResumeOnStart != nil && *p.cfg.ResumeOnStart {
		if err := p.resume(root); err != nil {
			cancel()
			p.waitWG(2 * time.Second)
			p.started.Store(false)
			p.rootCtx = nil
			p.queue.Reset()
			return fmt.Errorf("workpool: resume: %w", err)
		}
	} else {
		// 即使不 resume，也要为「Start 前已落库的延迟任务」挂上定时器。
		_ = p.armDelayedPending(root)
	}

	p.cfg.Logger.Info("workpool started",
		zap.String("pool", p.cfg.Name),
		zap.Int("workers", p.cfg.Workers),
		zap.Int("queue", p.cfg.QueueSize),
		zap.String("overflow", string(p.cfg.Overflow)),
		zap.Int64("resumed", p.resumed.Load()),
	)
	return nil
}

// Stop 优雅停机。若超时或 ctx 取消时仍有 goroutine，池标记为 ErrUnusable，不可再 Start。
func (p *Pool) Stop(ctx context.Context) error {
	if p.unusable.Load() {
		return ErrUnusable
	}
	if !p.started.Load() {
		return nil
	}
	p.stopping.Store(true)
	p.queue.Close()
	if p.cancel != nil {
		p.cancel()
	}

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	timeout := p.cfg.ShutdownTimeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-done:
		p.started.Store(false)
		p.rootCtx = nil
		p.cancel = nil
		p.queue.Reset() // 允许再次 Start
		p.stopping.Store(false)
		p.cfg.Logger.Info("workpool stopped", zap.String("pool", p.cfg.Name))
		return nil
	case <-ctx.Done():
		p.markUnusable("stop canceled")
		return fmt.Errorf("%w: %v", ErrUnusable, ctx.Err())
	case <-timer.C:
		p.markUnusable("shutdown timeout")
		return fmt.Errorf("%w: shutdown timeout after %s", ErrUnusable, timeout)
	}
}

func (p *Pool) markUnusable(reason string) {
	p.unusable.Store(true)
	p.started.Store(false)
	p.rootCtx = nil
	p.cfg.Logger.Error("workpool marked unusable",
		zap.String("pool", p.cfg.Name), zap.String("reason", reason))
}

func (p *Pool) waitWG(d time.Duration) {
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	}
}

// Submit 持久化并调度入队。
//
// 默认（StrictBackpressure=false）：队列满时作业进 spill，返回 (id, nil)，
// 并发出 EventQueueFull；勿把「满队」当提交失败。
// StrictBackpressure=true 时满队返回 (id, ErrQueueFull)（作业仍已落库+spill）。
//
// 未 Start 时默认也会进入内存队列/延迟调度；StrictSubmit=true 则返回 ErrNotStarted。
func (p *Pool) Submit(ctx context.Context, req SubmitRequest) (string, error) {
	if p.unusable.Load() {
		return "", ErrUnusable
	}
	if p.stopping.Load() {
		return "", ErrShuttingDown
	}
	if p.cfg.StrictSubmit && !p.started.Load() {
		return "", ErrNotStarted
	}

	p.mu.RLock()
	_, ok := p.handlers[req.Kind]
	p.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownKind, req.Kind)
	}

	now := p.cfg.Clock()
	id := req.ID
	if id == "" {
		id = idgen.UUIDv4()
	}
	maxAttempts := req.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = p.cfg.DefaultMaxAttempts
	}
	payload, err := marshalPayload(req.Payload)
	if err != nil {
		return "", err
	}
	scheduled := req.RunAt
	if scheduled.IsZero() {
		scheduled = now
	}

	job := &Job{
		ID:          id,
		Pool:        p.cfg.Name,
		Kind:        req.Kind,
		Payload:     payload,
		Status:      StatusPending,
		Attempts:    0,
		MaxAttempts: maxAttempts,
		Priority:    req.Priority,
		ScheduledAt: scheduled,
		CreatedAt:   now,
		UpdatedAt:   now,
		Meta:        req.Meta,
	}
	if err := p.cfg.Store.Save(ctx, job); err != nil {
		return "", err
	}
	p.submitted.Add(1)
	p.emit(EventSubmitted, *job, nil)

	if err := p.scheduleJob(ctx, job, true); err != nil {
		if errors.Is(err, ErrQueueFull) {
			p.rejected.Add(1)
			p.emit(EventQueueFull, *job, err)
			if p.cfg.StrictBackpressure {
				return id, err
			}
			return id, nil
		}
		// Block 中途 ctx 取消等：确保进入 spill，避免孤儿 pending
		p.queue.EnsureSpill(job.ID, job.Priority)
		return id, err
	}
	return id, nil
}

// SubmitBatch 批量提交；单个失败不回滚已成功项。
// 默认满队不中断后续（与 Submit 一致）；StrictBackpressure 时遇满队停止。
func (p *Pool) SubmitBatch(ctx context.Context, reqs []SubmitRequest) ([]string, error) {
	ids := make([]string, 0, len(reqs))
	for i, req := range reqs {
		id, err := p.Submit(ctx, req)
		if id != "" {
			ids = append(ids, id)
		}
		if err != nil {
			return ids, fmt.Errorf("workpool: SubmitBatch index %d: %w", i, err)
		}
	}
	return ids, nil
}

// Cancel 取消未终态作业；若正在执行则 cancel 其 JobContext。
func (p *Pool) Cancel(ctx context.Context, id string) error {
	if p.unusable.Load() {
		return ErrUnusable
	}
	job, err := p.cfg.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	if job.Pool != p.cfg.Name {
		return ErrNotFound
	}
	if job.Status.Terminal() {
		return nil
	}
	expect := job.Status
	now := p.cfg.Clock()
	job.Status = StatusCancelled
	job.FinishedAt = &now
	job.UpdatedAt = now
	job.LastError = trimErr("canceled")
	ok, err := p.persistCAS(ctx, job, expect)
	if err != nil {
		return err
	}
	p.queue.Remove(id)
	p.cancelJob(id) // 先打断 Handler，即使 CAS 输掉也尽量停副作用
	if !ok {
		// 已被别的路径终结（成功/失败/dead）
		return p.finishFromStore(ctx, id)
	}
	p.cancelled.Add(1)
	p.emit(EventCancelled, *job, nil)
	p.notifyWaiters(job)
	return nil
}

// Get 读取作业。
func (p *Pool) Get(ctx context.Context, id string) (*Job, error) {
	return p.cfg.Store.Get(ctx, id)
}

// ListJobs 列出本池作业（可按状态 / Kind / 分页过滤）。
func (p *Pool) ListJobs(ctx context.Context, q ListQuery) ([]*Job, error) {
	q.Pool = p.cfg.Name
	return p.cfg.Store.List(ctx, q)
}

// CountJobs 统计本池作业数。
func (p *Pool) CountJobs(ctx context.Context, q ListQuery) (int64, error) {
	q.Pool = p.cfg.Name
	return p.cfg.Store.Count(ctx, q)
}

// Delete 取消（若未终态）并删除作业及其日志。
func (p *Pool) Delete(ctx context.Context, id string) error {
	if p.unusable.Load() {
		return ErrUnusable
	}
	job, err := p.cfg.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	if job.Pool != p.cfg.Name {
		return ErrNotFound
	}
	if !job.Status.Terminal() {
		_ = p.Cancel(ctx, id)
	}
	p.queue.Remove(id)
	p.cancelJob(id)
	return p.cfg.Store.Delete(ctx, id)
}

// DeleteByStatus 删除本池下指定状态的作业及其日志。
func (p *Pool) DeleteByStatus(ctx context.Context, statuses ...Status) (int64, error) {
	if p.unusable.Load() {
		return 0, ErrUnusable
	}
	return p.cfg.Store.DeleteByStatus(ctx, p.cfg.Name, statuses...)
}

// Logs 读取作业日志。
func (p *Pool) Logs(ctx context.Context, id string, limit int) ([]JobLog, error) {
	return p.cfg.Store.ListLogs(ctx, id, limit)
}

// ClearLogs 清空某作业日志。
func (p *Pool) ClearLogs(ctx context.Context, id string) error {
	if _, err := p.Get(ctx, id); err != nil {
		return err
	}
	return p.cfg.Store.DeleteLogs(ctx, id)
}

// Position 查询作业排队位置。
func (p *Pool) Position(ctx context.Context, id string) (PositionInfo, error) {
	job, err := p.cfg.Store.Get(ctx, id)
	if err != nil {
		return PositionInfo{}, err
	}
	if job.Pool != p.cfg.Name {
		return PositionInfo{}, ErrNotFound
	}
	inQueue, index, ahead, waitingAdmit, admitAhead, qlen := p.queue.Position(id)
	now := p.cfg.Clock()
	info := PositionInfo{
		JobID:        id,
		Status:       job.Status,
		InQueue:      inQueue,
		Index:        index,
		Ahead:        ahead,
		QueueLen:     qlen,
		Running:      p.running.Load(),
		WaitingAdmit: waitingAdmit,
		AdmitAhead:   admitAhead,
		Delayed:      job.Status == StatusPending && job.ScheduledAt.After(now),
	}
	switch {
	case job.Status.Terminal():
		info.Ahead = -1
		info.Index = -1
		info.InQueue = false
		info.WaitingAdmit = false
		info.Delayed = false
	case job.Status == StatusRunning:
		info.InQueue = false
		info.Ahead = 0
		info.Index = -1
		info.WaitingAdmit = false
		info.Delayed = false
	case info.Delayed && !inQueue && !waitingAdmit:
		// 尚未进入就绪/spill：前面 ≈ 当前就绪 + spill（延迟到期后才会参与竞争）
		info.Ahead = qlen + p.queue.SpillLen()
	case job.Status == StatusPending && !inQueue && !waitingAdmit && !info.Delayed:
		// 应在队列但还没有（未 Start 且未入队的竞态，或仅落库）
		info.Ahead = qlen + p.queue.SpillLen()
	}
	_ = ctx
	return info, nil
}

// ListQueued 就绪队列快照（队首 Index=0）。
func (p *Pool) ListQueued() []QueueEntry {
	return p.queue.Snapshot()
}

// ListWaitingAdmit reject 策略下尚未进入就绪队列的作业。
func (p *Pool) ListWaitingAdmit() []QueueEntry {
	return p.queue.SpillSnapshot()
}

// Wait 阻塞直到作业进入终态或 ctx 取消。
func (p *Pool) Wait(ctx context.Context, id string) (*Job, error) {
	job, err := p.cfg.Store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if job.Status.Terminal() {
		return job, nil
	}

	ch := make(chan *Job, 1)
	p.waitMu.Lock()
	p.waiters[id] = append(p.waiters[id], ch)
	p.waitMu.Unlock()

	job, err = p.cfg.Store.Get(ctx, id)
	if err != nil {
		p.removeWaiter(id, ch)
		return nil, err
	}
	if job.Status.Terminal() {
		p.removeWaiter(id, ch)
		return job, nil
	}

	select {
	case <-ctx.Done():
		p.removeWaiter(id, ch)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, ctx.Err()
	case got := <-ch:
		return got, nil
	}
}

// WaitTimeout 在限时内等待终态；超时返回 ErrTimeout。
func (p *Pool) WaitTimeout(ctx context.Context, id string, d time.Duration) (*Job, error) {
	cctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return p.Wait(cctx, id)
}

// Stats 运行时快照。
func (p *Pool) Stats() Stats {
	return Stats{
		Name:      p.cfg.Name,
		Workers:   p.cfg.Workers,
		QueueLen:  p.queue.Len(),
		QueueCap:  p.queue.Cap(),
		SpillLen:  p.queue.SpillLen(),
		Overflow:  p.cfg.Overflow,
		Running:   p.running.Load(),
		Submitted: p.submitted.Load(),
		Succeeded: p.succeeded.Load(),
		Failed:    p.failed.Load(),
		Dead:      p.dead.Load(),
		Cancelled: p.cancelled.Load(),
		Resumed:   p.resumed.Load(),
		Rejected:  p.rejected.Load(),
		Started:   p.started.Load(),
		Unusable:  p.unusable.Load(),
	}
}

// Store 暴露底层 Store（迁移/运维）。
func (p *Pool) Store() Store { return p.cfg.Store }

// scheduleJob 按 ScheduledAt 延迟调度或立即入队（不占用 worker 睡眠）。
// allowBlock：仅 Submit 为 true；resume/内部调度一律 Reject，避免 Start 死锁。
func (p *Pool) scheduleJob(ctx context.Context, job *Job, allowBlock bool) error {
	now := p.cfg.Clock()
	if job.ScheduledAt.After(now) {
		// 未 Start：只落库，等 Start/resume/armDelayed 再挂定时器。
		if !p.started.Load() || p.rootCtx == nil {
			return nil
		}
		p.scheduleEnqueue(job.ID, job.Priority, job.ScheduledAt)
		return nil
	}
	policy := OverflowReject
	if allowBlock && p.started.Load() && p.cfg.Overflow == OverflowBlock {
		policy = OverflowBlock
	}
	return p.queue.Push(ctx, job.ID, job.Priority, policy)
}

func (p *Pool) scheduleEnqueue(id string, priority int, when time.Time) {
	root := p.rootCtx
	if root == nil {
		return
	}
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		if err := waitUntil(root, p.cfg.Clock, when); err != nil {
			return
		}
		if p.stopping.Load() || p.unusable.Load() {
			return
		}
		_ = p.enqueueReady(id, priority)
	}()
}

func (p *Pool) resume(ctx context.Context) error {
	jobs, err := p.cfg.Store.ListByStatus(ctx, p.cfg.Name,
		StatusPending, StatusRunning, StatusFailed)
	if err != nil {
		return err
	}
	now := p.cfg.Clock()
	for _, job := range jobs {
		if job.Status.Terminal() {
			continue
		}
		if job.Status == StatusRunning {
			job.Status = StatusPending
			job.StartedAt = nil
			job.LastError = trimErr("interrupted by restart")
			job.UpdatedAt = now
			if err := p.persistUpdate(ctx, job); err != nil {
				return err
			}
		}
		if job.Status == StatusFailed && job.Attempts < job.MaxAttempts {
			job.Status = StatusPending
			job.UpdatedAt = now
			if err := p.persistUpdate(ctx, job); err != nil {
				return err
			}
		}
		if job.Status == StatusFailed && job.Attempts >= job.MaxAttempts {
			job.Status = StatusDead
			job.FinishedAt = &now
			job.UpdatedAt = now
			_ = p.persistUpdate(ctx, job)
			p.dead.Add(1)
			p.notifyWaiters(job)
			continue
		}
		if serr := p.scheduleJob(ctx, job, false); serr != nil {
			if errors.Is(serr, ErrQueueFull) {
				p.rejected.Add(1)
			} else {
				p.cfg.Logger.Warn("resume schedule failed",
					zap.String("jobId", job.ID), zap.Error(serr))
				continue
			}
		}
		p.resumed.Add(1)
		p.emit(EventResumed, *job, nil)
	}
	return nil
}

// armDelayedPending 为 Store 中尚未到期的 pending 挂定时器（ResumeOnStart=false 时仍需要）。
func (p *Pool) armDelayedPending(ctx context.Context) error {
	jobs, err := p.cfg.Store.ListByStatus(ctx, p.cfg.Name, StatusPending)
	if err != nil {
		return err
	}
	now := p.cfg.Clock()
	for _, job := range jobs {
		if !job.ScheduledAt.After(now) {
			continue
		}
		_ = p.scheduleJob(ctx, job, false)
	}
	return nil
}

func (p *Pool) enqueueReady(id string, priority int) error {
	return p.queue.Push(context.Background(), id, priority, OverflowReject)
}

func (p *Pool) worker(ctx context.Context, idx int) {
	defer p.wg.Done()
	log := p.cfg.Logger.With(zap.Int("worker", idx), zap.String("pool", p.cfg.Name))
	for {
		id, ok := p.queue.Pop(ctx)
		if !ok {
			return
		}
		if err := p.process(ctx, id); err != nil && !errors.Is(err, context.Canceled) {
			log.Warn("process job", zap.String("jobId", id), zap.Error(err))
		}
	}
}

func (p *Pool) process(ctx context.Context, id string) error {
	// 落库用脱离 cancel 的 ctx，避免 Stop 取消导致终态写不进去、Wait 挂死。
	storeCtx := context.WithoutCancel(ctx)

	job, err := p.cfg.Store.Get(storeCtx, id)
	if err != nil {
		return err
	}
	if job.Status.Terminal() {
		return nil
	}

	// 未到点：还回调度，立刻释放 worker（不在此睡眠）
	now := p.cfg.Clock()
	if job.ScheduledAt.After(now) {
		p.scheduleEnqueue(id, job.Priority, job.ScheduledAt)
		return nil
	}

	p.mu.RLock()
	h, ok := p.handlers[job.Kind]
	p.mu.RUnlock()
	if !ok {
		expect := job.Status
		job.Status = StatusDead
		job.LastError = trimErr(fmt.Sprintf("%v: %s", ErrUnknownKind, job.Kind))
		fin := p.cfg.Clock()
		job.FinishedAt = &fin
		job.UpdatedAt = fin
		_, _ = p.persistCAS(storeCtx, job, expect)
		p.dead.Add(1)
		p.emit(EventDead, *job, ErrUnknownKind)
		p.notifyWaiters(job)
		return ErrUnknownKind
	}

	expect := job.Status
	job.Status = StatusRunning
	job.Attempts++
	startAt := p.cfg.Clock()
	job.StartedAt = &startAt
	job.UpdatedAt = startAt
	job.LastError = ""
	okCAS, err := p.persistCAS(storeCtx, job, expect)
	if err != nil {
		_ = p.enqueueReady(id, job.Priority)
		return err
	}
	if !okCAS {
		// 已被 Cancel 等抢先
		return p.finishFromStore(storeCtx, id)
	}

	jctx, jcancel := context.WithCancel(ctx)
	p.setJobCancel(id, jcancel)
	defer func() {
		jcancel()
		p.clearJobCancel(id)
	}()

	p.running.Add(1)
	p.emit(EventStarted, *job, nil)

	jc := &jobContext{Context: jctx, pool: p, job: *job}
	runErr := safeRun(h, jc)
	p.running.Add(-1)

	latest, gerr := p.cfg.Store.Get(storeCtx, id)
	if gerr != nil {
		mem := *job
		if runErr == nil {
			mem.Status = StatusSucceeded
			mem.Result = jc.result
		} else if errors.Is(runErr, context.Canceled) {
			mem.Status = StatusCancelled
			mem.LastError = trimErr("canceled")
		} else {
			mem.Status = StatusDead
			mem.LastError = trimErr(runErr.Error())
		}
		fin := p.cfg.Clock()
		mem.FinishedAt = &fin
		p.notifyWaiters(&mem)
		return gerr
	}
	if latest.Status == StatusCancelled {
		p.notifyWaiters(latest)
		return nil
	}
	if errors.Is(runErr, context.Canceled) {
		fin := p.cfg.Clock()
		latest.Status = StatusCancelled
		latest.FinishedAt = &fin
		latest.UpdatedAt = fin
		latest.LastError = trimErr("canceled")
		ok, _ := p.persistCAS(storeCtx, latest, StatusRunning)
		if ok {
			p.cancelled.Add(1)
			p.emit(EventCancelled, *latest, runErr)
		}
		return p.finishFromStore(storeCtx, id)
	}

	finished := p.cfg.Clock()
	latest.UpdatedAt = finished
	if runErr == nil {
		latest.Status = StatusSucceeded
		latest.Result = jc.result
		latest.FinishedAt = &finished
		latest.LastError = ""
		ok, err := p.persistCAS(storeCtx, latest, StatusRunning)
		if err != nil {
			p.cfg.Logger.Error("persist succeeded failed; waiters notified in-memory (at-least-once on resume)",
				zap.String("jobId", id), zap.Error(err))
			p.succeeded.Add(1)
			p.emit(EventSucceeded, *latest, nil)
			p.notifyWaiters(latest)
			return err
		}
		if !ok {
			return p.finishFromStore(storeCtx, id)
		}
		p.succeeded.Add(1)
		p.emit(EventSucceeded, *latest, nil)
		p.notifyWaiters(latest)
		return nil
	}

	latest.LastError = trimErr(runErr.Error())
	p.failed.Add(1)
	p.emit(EventFailed, *latest, runErr)

	if latest.Attempts >= latest.MaxAttempts {
		latest.Status = StatusDead
		latest.FinishedAt = &finished
		ok, err := p.persistCAS(storeCtx, latest, StatusRunning)
		if err != nil {
			p.cfg.Logger.Error("persist dead failed; waiters notified in-memory",
				zap.String("jobId", id), zap.Error(err))
			p.dead.Add(1)
			p.emit(EventDead, *latest, runErr)
			p.notifyWaiters(latest)
			return err
		}
		if !ok {
			return p.finishFromStore(storeCtx, id)
		}
		p.dead.Add(1)
		p.emit(EventDead, *latest, runErr)
		p.notifyWaiters(latest)
		return nil
	}

	delay := p.cfg.backoff(latest.Attempts)
	latest.Status = StatusPending
	latest.ScheduledAt = finished.Add(delay)
	latest.StartedAt = nil
	casOK, casErr := p.persistCAS(storeCtx, latest, StatusRunning)
	if casErr != nil {
		p.cfg.Logger.Error("persist retry state failed; scheduling in-memory anyway",
			zap.String("jobId", id), zap.Error(casErr))
		// 仍调度，避免 stranded running + Wait 挂死
		p.emit(EventRetry, *latest, runErr)
		p.scheduleEnqueue(latest.ID, latest.Priority, latest.ScheduledAt)
		return casErr
	}
	if !casOK {
		return p.finishFromStore(storeCtx, id)
	}
	p.emit(EventRetry, *latest, runErr)
	p.scheduleEnqueue(latest.ID, latest.Priority, latest.ScheduledAt)
	return nil
}

func (p *Pool) finishFromStore(ctx context.Context, id string) error {
	cur, err := p.cfg.Store.Get(context.WithoutCancel(ctx), id)
	if err != nil {
		return err
	}
	p.notifyWaiters(cur)
	return nil
}

func (p *Pool) persistUpdate(ctx context.Context, job *Job) error {
	ctx = context.WithoutCancel(ctx)
	var last error
	for i := 0; i < persistRetries; i++ {
		if err := p.cfg.Store.Update(ctx, job); err == nil {
			return nil
		} else {
			last = err
		}
		time.Sleep(time.Duration(10*(i+1)) * time.Millisecond)
	}
	return last
}

func (p *Pool) persistCAS(ctx context.Context, job *Job, expect Status) (bool, error) {
	ctx = context.WithoutCancel(ctx)
	var last error
	for i := 0; i < persistRetries; i++ {
		ok, err := p.cfg.Store.CompareAndUpdate(ctx, job, expect)
		if err == nil {
			return ok, nil
		}
		last = err
		time.Sleep(time.Duration(10*(i+1)) * time.Millisecond)
	}
	return false, last
}

func (p *Pool) setJobCancel(id string, cancel context.CancelFunc) {
	p.jobMu.Lock()
	defer p.jobMu.Unlock()
	if old, ok := p.jobCancels[id]; ok {
		old()
	}
	p.jobCancels[id] = cancel
}

func (p *Pool) clearJobCancel(id string) {
	p.jobMu.Lock()
	defer p.jobMu.Unlock()
	delete(p.jobCancels, id)
}

func (p *Pool) cancelJob(id string) {
	p.jobMu.Lock()
	cancel, ok := p.jobCancels[id]
	if ok {
		delete(p.jobCancels, id)
	}
	p.jobMu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
}

func (p *Pool) notifyWaiters(job *Job) {
	if job == nil || !job.Status.Terminal() {
		return
	}
	p.waitMu.Lock()
	chs := p.waiters[job.ID]
	delete(p.waiters, job.ID)
	p.waitMu.Unlock()
	for _, ch := range chs {
		select {
		case ch <- cloneJob(job):
		default:
		}
	}
}

func (p *Pool) removeWaiter(id string, ch chan *Job) {
	p.waitMu.Lock()
	defer p.waitMu.Unlock()
	chs := p.waiters[id]
	for i, c := range chs {
		if c == ch {
			p.waiters[id] = append(chs[:i], chs[i+1:]...)
			break
		}
	}
	if len(p.waiters[id]) == 0 {
		delete(p.waiters, id)
	}
}

func (p *Pool) emit(t EventType, job Job, err error) {
	if p.cfg.OnEvent == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			p.cfg.Logger.Error("workpool OnEvent panic",
				zap.Any("recover", r), zap.String("event", string(t)))
		}
	}()
	p.cfg.OnEvent(Event{Type: t, Job: job, Err: err, Timestamp: p.cfg.Clock()})
}

func safeRun(h Handler, jc *jobContext) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("workpool: panic: %v", r)
		}
	}()
	return h(jc)
}

func marshalPayload(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case json.RawMessage:
		return append(json.RawMessage(nil), x...), nil
	case []byte:
		return append(json.RawMessage(nil), x...), nil
	case string:
		return json.RawMessage(x), nil
	default:
		b, err := json.Marshal(v)
		return b, err
	}
}

func trimErr(s string) string {
	const maxRunes = 2048
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}
