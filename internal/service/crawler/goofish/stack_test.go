// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

func TestNewStackAndCrawlDeps(t *testing.T) {
	radar := newStubRadarPool()
	stack := NewStack(radar)
	if stack.Sessions == nil || stack.Fetcher.Factory == nil {
		t.Fatal("incomplete stack")
	}
	deps := stack.CrawlDeps()
	if deps.Sessions == nil || deps.Fetcher == nil || deps.Parser == nil || deps.Risk == nil {
		t.Fatal(deps)
	}
	nilStack := NewStackFromPool(nil)
	if _, err := nilStack.Sessions.Acquire(); err != ErrNoCollector {
		t.Fatalf("%v", err)
	}
	_ = (*Stack)(nil).CrawlDeps()
}

func TestStackPipelineEndToEnd(t *testing.T) {
	radar := newStubRadarPool()
	sessions := NewPoolSessions(radar)
	fetcher := Fetcher{Bridge: Bridge{Factory: func(_ context.Context, sess *crawl.Session) (collect.Collector, func(), error) {
		return fakeCollector{search: []collect.Item{{ItemID: "1", Title: "t"}}}, func() {}, nil
	}}}
	stack := NewStack(radar)
	h := crawl.NewHandler(crawl.Deps{
		Sessions: sessions,
		Fetcher:  fetcher,
		Parser:   stack.Parser,
		Risk:     crawl.RiskBridge{Inner: stack.Risk},
	})
	if err := h(context.Background(), &workpool.Job{
		Target: "kw", Meta: map[string]string{crawl.MetaTask: string(crawl.TaskSearch)},
	}, stackLog{}); err != nil {
		t.Fatal(err)
	}
	if radar.leases != 0 {
		t.Fatal(radar.leases)
	}
}

type stackLog struct{}

func (stackLog) Info(string, ...string)  {}
func (stackLog) Warn(string, ...string)  {}
func (stackLog) Error(string, ...string) {}
func (stackLog) Debug(string, ...string) {}
