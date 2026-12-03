// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"context"
	"errors"
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

type stubFetcher struct {
	raw *FetchResult
	err error
}

func (s stubFetcher) Fetch(context.Context, FetchRequest) (*FetchResult, error) {
	return s.raw, s.err
}

type stubParser struct {
	items []Item
	err   error
}

func (s stubParser) Parse(context.Context, *workpool.Job, *FetchResult) ([]Item, error) {
	return s.items, s.err
}

func TestCrawlHandlerSuccess(t *testing.T) {
	h := NewCrawlHandler(CrawlDeps{
		Sessions: NewMemorySessionPool(Session{ID: "s", Enabled: true}),
		Fetcher:  stubFetcher{raw: &FetchResult{StatusCode: 200}},
		Parser:   stubParser{items: []Item{{ID: "1"}}},
	})
	err := h(context.Background(), &workpool.Job{ID: "j", Target: "t", Meta: map[string]string{}}, nopLogger{})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCrawlHandlerCancelAndErrors(t *testing.T) {
	h := NewCrawlHandler(CrawlDeps{
		Sessions: NewMemorySessionPool(Session{ID: "s", Enabled: true}),
		Fetcher:  stubFetcher{err: errors.New("fetch")},
	})
	err := h(context.Background(), &workpool.Job{Meta: map[string]string{"cancel_requested": "1"}}, nopLogger{})
	if err == nil {
		t.Fatal("cancel")
	}
	err = h(context.Background(), &workpool.Job{Meta: map[string]string{}}, nopLogger{})
	if err == nil {
		t.Fatal("fetch err")
	}

	h2 := NewCrawlHandler(CrawlDeps{
		Sessions: NewMemorySessionPool(),
	})
	if err := h2(context.Background(), &workpool.Job{Meta: map[string]string{}}, nopLogger{}); err != ErrNoSession {
		t.Fatalf("%v", err)
	}
}

type nopLogger struct{}

func (nopLogger) Info(string, ...string)  {}
func (nopLogger) Warn(string, ...string)  {}
func (nopLogger) Error(string, ...string) {}
func (nopLogger) Debug(string, ...string) {}
