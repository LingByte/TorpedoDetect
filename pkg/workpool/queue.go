// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"sync"
	"sync/atomic"
)

// OverflowPolicy 内存就绪队列满时的行为。
type OverflowPolicy string

const (
	// OverflowReject 队列满立即返回 ErrQueueFull。
	// 作业已落库为 pending，随后由 admit 在有空位时自动入队。
	OverflowReject OverflowPolicy = "reject"

	// OverflowBlock 阻塞直到有空位、ctx 取消或池停机。
	OverflowBlock OverflowPolicy = "block"
)

// QueueEntry 就绪队列中的一项（可被 Position / ListQueued 观察）。
type QueueEntry struct {
	ID       string `json:"id"`
	Priority int    `json:"priority"`
	Index    int    `json:"index"` // 0 = 队首（下一个被 worker 取走）
	Ahead    int    `json:"ahead"` // 前面还有几个；队首为 0
}

// PositionInfo 某作业相对就绪队列的位置。
type PositionInfo struct {
	JobID        string `json:"jobId"`
	Status       Status `json:"status"`
	InQueue      bool   `json:"inQueue"`      // 是否已在内存就绪队列
	Index        int    `json:"index"`        // InQueue 时的下标
	Ahead        int    `json:"ahead"`        // 前面还有几个（就绪+spill）；终态为 -1
	QueueLen     int    `json:"queueLen"`     // 当前就绪队列长度
	Running      int64  `json:"running"`      // 正在执行的 worker 数
	WaitingAdmit bool   `json:"waitingAdmit"` // 已落库但因满队尚未进入就绪队列
	AdmitAhead   int    `json:"admitAhead"`   // spill 中排在前面的数量
	Delayed      bool   `json:"delayed"`      // ScheduledAt 未到，尚未竞争就绪队列
}

// queueItem 就绪队列元素。
type queueItem struct {
	id       string
	priority int
	seq      int64
}

// waitQueue 有界优先队列：priority 大优先，同优先按 seq FIFO。
// 支持 Position 查询与 OverflowReject / OverflowBlock。
type waitQueue struct {
	mu       sync.Mutex
	cond     *sync.Cond
	items    []queueItem
	inQueue  map[string]struct{}
	capacity int
	closed   bool
	seq      atomic.Int64

	// spill：Reject 策略下未能入队的 ID（保持提交顺序），有空位时 admit。
	spill   []spillItem
	inSpill map[string]struct{}
}

type spillItem struct {
	id       string
	priority int
	seq      int64
}

func newWaitQueue(capacity int) *waitQueue {
	if capacity <= 0 {
		capacity = 1
	}
	q := &waitQueue{
		items:    make([]queueItem, 0, capacity),
		inQueue:  make(map[string]struct{}),
		capacity: capacity,
		inSpill:  make(map[string]struct{}),
	}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *waitQueue) Cap() int { return q.capacity }

func (q *waitQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

func (q *waitQueue) SpillLen() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.spill)
}

// Close 唤醒所有阻塞的 Push/Pop。
func (q *waitQueue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}

// Reset 清空并重新打开队列（干净 Stop 后供再次 Start）。
func (q *waitQueue) Reset() {
	q.mu.Lock()
	q.closed = false
	q.items = q.items[:0]
	q.spill = q.spill[:0]
	q.inQueue = make(map[string]struct{})
	q.inSpill = make(map[string]struct{})
	q.mu.Unlock()
	q.cond.Broadcast()
}

// EnsureSpill 确保 id 在就绪队列或 spill 中（Block 中途取消时防孤儿）。
func (q *waitQueue) EnsureSpill(id string, priority int) {
	if id == "" {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	if _, ok := q.inQueue[id]; ok {
		return
	}
	if _, ok := q.inSpill[id]; ok {
		return
	}
	if len(q.items) < q.capacity {
		q.insertLocked(id, priority)
		q.cond.Signal()
		return
	}
	q.addSpillLocked(id, priority)
}

// Push 按策略入队。已在队列中则忽略（幂等）。
// Reject 且满：写入 spill 并返回 ErrQueueFull。
func (q *waitQueue) Push(ctx context.Context, id string, priority int, policy OverflowPolicy) error {
	if id == "" {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return ErrShuttingDown
	}
	if _, ok := q.inQueue[id]; ok {
		return nil
	}
	// 已在 spill 中：等 admit，不重复
	if _, ok := q.inSpill[id]; ok {
		if policy == OverflowBlock {
			return q.blockUntilPushed(ctx, id, priority)
		}
		return ErrQueueFull
	}

	if len(q.items) < q.capacity {
		q.insertLocked(id, priority)
		q.cond.Signal()
		return nil
	}

	switch policy {
	case OverflowBlock:
		return q.blockUntilPushed(ctx, id, priority)
	default: // OverflowReject
		q.addSpillLocked(id, priority)
		return ErrQueueFull
	}
}

// blockUntilPushed 调用方已持有 q.mu。
func (q *waitQueue) blockUntilPushed(ctx context.Context, id string, priority int) error {
	// 用 ctx 轮询唤醒：另起 goroutine 在 Done 时 Broadcast
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		q.cond.Broadcast()
		close(done)
	})
	defer stop()

	for {
		if q.closed {
			return ErrShuttingDown
		}
		if _, ok := q.inQueue[id]; ok {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(q.items) < q.capacity {
			// 若仍在 spill，先摘掉
			q.removeSpillLocked(id)
			q.insertLocked(id, priority)
			q.cond.Signal()
			return nil
		}
		q.cond.Wait()
	}
}

func (q *waitQueue) insertLocked(id string, priority int) {
	seq := q.seq.Add(1)
	item := queueItem{id: id, priority: priority, seq: seq}
	i := len(q.items)
	for j, existing := range q.items {
		if priority > existing.priority || (priority == existing.priority && seq < existing.seq) {
			i = j
			break
		}
	}
	q.items = append(q.items, queueItem{})
	copy(q.items[i+1:], q.items[i:])
	q.items[i] = item
	q.inQueue[id] = struct{}{}
}

func (q *waitQueue) addSpillLocked(id string, priority int) {
	if _, ok := q.inSpill[id]; ok {
		return
	}
	seq := q.seq.Add(1)
	q.spill = append(q.spill, spillItem{id: id, priority: priority, seq: seq})
	// spill 也按优先排序，便于 admit
	q.sortSpillLocked()
	q.inSpill[id] = struct{}{}
}

func (q *waitQueue) sortSpillLocked() {
	s := q.spill
	for i := 1; i < len(s); i++ {
		j := i
		for j > 0 {
			a, b := s[j-1], s[j]
			if a.priority > b.priority || (a.priority == b.priority && a.seq <= b.seq) {
				break
			}
			s[j-1], s[j] = s[j], s[j-1]
			j--
		}
	}
}

func (q *waitQueue) removeSpillLocked(id string) {
	if _, ok := q.inSpill[id]; !ok {
		return
	}
	delete(q.inSpill, id)
	for i, it := range q.spill {
		if it.id == id {
			q.spill = append(q.spill[:i], q.spill[i+1:]...)
			return
		}
	}
}

// Pop 取出队首；空则阻塞直到有元素、关闭或 ctx 取消。
func (q *waitQueue) Pop(ctx context.Context) (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		q.cond.Broadcast()
		close(done)
	})
	defer stop()

	for {
		if len(q.items) > 0 {
			it := q.items[0]
			q.items = q.items[1:]
			delete(q.inQueue, it.id)
			// 空位出现：尝试 admit spill
			q.admitOneLocked()
			q.cond.Broadcast()
			return it.id, true
		}
		if q.closed || ctx.Err() != nil {
			return "", false
		}
		q.cond.Wait()
	}
}

// AdmitSpill 把 spill 尽量灌进就绪队列；返回新入队数量。
func (q *waitQueue) AdmitSpill() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for q.admitOneLocked() {
		n++
	}
	if n > 0 {
		q.cond.Broadcast()
	}
	return n
}

func (q *waitQueue) admitOneLocked() bool {
	if len(q.spill) == 0 || len(q.items) >= q.capacity {
		return false
	}
	it := q.spill[0]
	q.spill = q.spill[1:]
	delete(q.inSpill, it.id)
	if _, ok := q.inQueue[it.id]; ok {
		return true
	}
	// 直接插入，保留原 priority/seq 语义：用新 seq 亦可，这里沿用 priority
	q.insertLocked(it.id, it.priority)
	return true
}

// Remove 从就绪队列或 spill 移除（Cancel 用）。
func (q *waitQueue) Remove(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	removed := false
	if _, ok := q.inQueue[id]; ok {
		for i, it := range q.items {
			if it.id == id {
				q.items = append(q.items[:i], q.items[i+1:]...)
				delete(q.inQueue, id)
				removed = true
				break
			}
		}
	}
	if _, ok := q.inSpill[id]; ok {
		q.removeSpillLocked(id)
		removed = true
	}
	if removed {
		q.admitOneLocked()
		q.cond.Broadcast()
	}
	return removed
}

// Position 查询 id 在就绪队列 / spill 中的位置。
func (q *waitQueue) Position(id string) (inQueue bool, index, ahead int, waitingAdmit bool, admitAhead int, queueLen int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	queueLen = len(q.items)
	for i, it := range q.items {
		if it.id == id {
			return true, i, i, false, 0, queueLen
		}
	}
	for i, it := range q.spill {
		if it.id == id {
			// 前面 = 整个就绪队列 + spill 中更靠前的
			return false, -1, queueLen + i, true, i, queueLen
		}
	}
	return false, -1, -1, false, 0, queueLen
}

// Snapshot 就绪队列快照（含 Ahead）。
func (q *waitQueue) Snapshot() []QueueEntry {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]QueueEntry, len(q.items))
	for i, it := range q.items {
		out[i] = QueueEntry{ID: it.id, Priority: it.priority, Index: i, Ahead: i}
	}
	return out
}

// SpillSnapshot admit 等待列表快照。
func (q *waitQueue) SpillSnapshot() []QueueEntry {
	q.mu.Lock()
	defer q.mu.Unlock()
	base := len(q.items)
	out := make([]QueueEntry, len(q.spill))
	for i, it := range q.spill {
		out[i] = QueueEntry{ID: it.id, Priority: it.priority, Index: i, Ahead: base + i}
	}
	return out
}
