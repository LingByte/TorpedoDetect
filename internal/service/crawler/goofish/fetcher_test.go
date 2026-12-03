// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

type fakeCollector struct {
	search []collect.Item
	err    error
}

func (f fakeCollector) Name() string { return "fake" }
func (f fakeCollector) Search(context.Context, collect.Query) ([]collect.Item, error) {
	return f.search, f.err
}
func (f fakeCollector) EnrichDetails(_ context.Context, items []collect.Item, _ collect.EnrichProgress) error {
	if f.err != nil {
		return f.err
	}
	for i := range items {
		items[i].Description = "d"
	}
	return nil
}

func TestFetcherSearchDetailEnrich(t *testing.T) {
	f := Fetcher{Bridge: Bridge{Factory: func(context.Context, *crawl.Session) (collect.Collector, func(), error) {
		return fakeCollector{search: []collect.Item{{ItemID: "1", Title: "a"}}}, func() {}, nil
	}}}
	job := &workpool.Job{Target: "kw", Meta: map[string]string{crawl.MetaTask: string(crawl.TaskSearch)}}
	raw, err := f.Fetch(context.Background(), crawl.FetchRequest{Job: job, Session: &crawl.Session{ID: "s"}})
	if err != nil || raw.StatusCode != 200 {
		t.Fatal(err, raw)
	}

	f2 := Fetcher{Bridge: Bridge{Factory: func(context.Context, *crawl.Session) (collect.Collector, func(), error) {
		return fakeCollector{}, func() {}, nil
	}}}
	job2 := &workpool.Job{Meta: map[string]string{crawl.MetaTask: string(crawl.TaskDetail), crawl.MetaItemID: "x"}}
	raw, err = f2.Fetch(context.Background(), crawl.FetchRequest{Job: job2, Session: &crawl.Session{ID: "s"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []collect.Item
	_ = json.Unmarshal(raw.Body, &got)
	if len(got) != 1 || got[0].Description != "d" {
		t.Fatalf("%+v", got)
	}

	body, _ := json.Marshal([]collect.Item{{ItemID: "e"}})
	job3 := &workpool.Job{Meta: map[string]string{
		crawl.MetaTask: string(crawl.TaskEnrich), crawl.MetaItemsJSON: string(body),
	}}
	raw, err = f2.Fetch(context.Background(), crawl.FetchRequest{Job: job3, Session: &crawl.Session{ID: "s"}})
	if err != nil || raw == nil {
		t.Fatal(err)
	}
}

func TestFetcherRiskAndValidation(t *testing.T) {
	f := Fetcher{Bridge: Bridge{Factory: func(context.Context, *crawl.Session) (collect.Collector, func(), error) {
		return fakeCollector{err: radarGoofish.ErrNeedCaptcha}, func() {}, nil
	}}}
	raw, err := f.Fetch(context.Background(), crawl.FetchRequest{
		Job: &workpool.Job{Target: "k"}, Session: &crawl.Session{ID: "s"},
	})
	if !errors.Is(err, radarGoofish.ErrNeedCaptcha) || raw == nil || raw.RiskHint != risk.HintRisk || raw.ErrType != risk.ErrTypeCaptcha {
		t.Fatalf("%v %+v", err, raw)
	}

	_, err = (Fetcher{}).Fetch(context.Background(), crawl.FetchRequest{
		Job: &workpool.Job{Target: "k"}, Session: &crawl.Session{ID: "s"},
	})
	if !errors.Is(err, ErrNoCollector) {
		t.Fatal(err)
	}
	_, err = (Fetcher{Bridge: Bridge{Factory: func(context.Context, *crawl.Session) (collect.Collector, func(), error) {
		return fakeCollector{}, nil, nil
	}}}).Fetch(context.Background(), crawl.FetchRequest{Job: nil})
	if err == nil {
		t.Fatal("nil job")
	}
	_, err = (Fetcher{Bridge: Bridge{Factory: func(context.Context, *crawl.Session) (collect.Collector, func(), error) {
		return fakeCollector{}, nil, nil
	}}}).Fetch(context.Background(), crawl.FetchRequest{
		Job: &workpool.Job{Meta: map[string]string{crawl.MetaTask: string(crawl.TaskDetail)}}, Session: &crawl.Session{ID: "s"},
	})
	if err == nil {
		t.Fatal("empty item_id")
	}
}
