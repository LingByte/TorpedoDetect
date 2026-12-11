// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

// Package workpool 提供可持久化、可重启续跑的通用协程池。
//
// # 最小用法
//
//	pool, _ := workpool.New(workpool.Config{
//	    Name: "radar", Workers: 4, Store: store,
//	    Overflow: workpool.OverflowReject, // 或 OverflowBlock
//	    Handlers: map[string]workpool.Handler{"enrich": enrichFn},
//	})
//	// Start 与调用方 ctx 的取消解耦；用 Stop 停机
//	_ = pool.Start(context.Background())
//	id, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "enrich", Payload: raw})
//	// 默认满队返回 err==nil（进 spill）；StrictBackpressure 时才返回 ErrQueueFull
//	pos, _ := pool.Position(ctx, id)
//	job, _ := pool.Wait(ctx, id)
//	_ = pool.Stop(ctx)
//
// # 队列满策略
//
//   - OverflowReject（默认）：作业进 spill，有空位自动 admit。
//     Submit 默认仍返回 nil；看 Stats.Rejected / EventQueueFull。
//   - OverflowBlock：阻塞直到有空位或 ctx 取消。
//   - StrictBackpressure：Reject 满队时 Submit 返回 ErrQueueFull（仍已受理）。
//
// # 语义要点
//
//   - 延迟任务（RunAt / 重试退避）不占用 worker：到期后再入就绪队列。
//   - Cancel 会取消正在执行的 JobContext。
//   - Stop 超时会使池变为 ErrUnusable，必须 New 新实例。
//   - Handler 成功但落库失败时仍会唤醒 Wait（内存终态）；恢复后可能再跑一次（at-least-once）。
package workpool
