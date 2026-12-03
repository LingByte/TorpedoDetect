// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

type memSess struct{ s Session }

func (m *memSess) Acquire() (*Session, error) { cp := m.s; return &cp, nil }
func (m *memSess) Release(*Session)           {}
func (m *memSess) Cool(string, time.Time)     {}
func (m *memSess) CountEnabled() int          { return 1 }
func (m *memSess) CountAvailable() int        { return 1 }

type stubFetch struct {
	raw *FetchResult
	err error
}

func (s stubFetch) Fetch(context.Context, FetchRequest) (*FetchResult, error) {
	return s.raw, s.err
}

type stubParse struct {
	items []Item
}

func (s stubParse) Parse(context.Context, *workpool.Job, *FetchResult) ([]Item, error) {
	return s.items, nil
}

type nopLog struct{}

func (nopLog) Info(string, ...string)  {}
func (nopLog) Warn(string, ...string)  {}
func (nopLog) Error(string, ...string) {}
func (nopLog) Debug(string, ...string) {}

func TestPipelineSuccessAndCancel(t *testing.T) {
	h := NewHandler(Deps{
		Sessions: &memSess{s: Session{ID: "s", Enabled: true}},
		Fetcher:  stubFetch{raw: &FetchResult{StatusCode: 200}},
		Parser:   stubParse{items: []Item{{ID: "1"}}},
	})
	if err := h(context.Background(), &workpool.Job{Target: "t", Meta: map[string]string{}}, nopLog{}); err != nil {
		t.Fatal(err)
	}
	err := h(context.Background(), &workpool.Job{Meta: map[string]string{"cancel_requested": "1"}}, nopLog{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := h(ctx, &workpool.Job{Meta: map[string]string{}}, nopLog{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}

func TestPipelineFetchError(t *testing.T) {
	h := NewHandler(Deps{
		Sessions: &memSess{s: Session{ID: "s"}},
		Fetcher:  stubFetch{err: errors.New("boom")},
	})
	if err := h(context.Background(), &workpool.Job{Meta: map[string]string{}}, nopLog{}); err == nil {
		t.Fatal("want fetch err")
	}
}

func TestPipelineRequiresSessions(t *testing.T) {
	h := NewHandler(Deps{Fetcher: stubFetch{raw: &FetchResult{}}})
	if err := h(context.Background(), &workpool.Job{Meta: map[string]string{}}, nopLog{}); err == nil {
		t.Fatal("want session pool required")
	}
}
