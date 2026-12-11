// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool_test

import (
	"context"
	"fmt"

	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"go.uber.org/zap"
)

func ExamplePool() {
	store := workpool.NewMemoryStore()
	// 生产环境：store, _ := workpool.NewGormStore(db)

	pool, err := workpool.New(workpool.Config{
		Name:     "demo",
		Workers:  2,
		Store:    store,
		Overflow: workpool.OverflowReject, // or OverflowBlock
		Logger:   zap.NewNop(),
		Handlers: map[string]workpool.Handler{
			"ping": func(ctx workpool.JobContext) error {
				ctx.Infof("handling %s", ctx.Job().ID)
				return ctx.SetResult(map[string]string{"pong": "1"})
			},
		},
	})
	if err != nil {
		panic(err)
	}

	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		panic(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	id, err := pool.Submit(ctx, workpool.SubmitRequest{
		Kind:    "ping",
		Payload: map[string]int{"n": 1},
	})
	if err != nil {
		panic(err)
	}
	pos, _ := pool.Position(ctx, id)
	_, _ = pool.Wait(ctx, id)
	fmt.Println(len(id) > 0 && pos.Ahead >= 0)
	// Output: true
}
