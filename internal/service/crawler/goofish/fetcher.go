// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/radarstore"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// Fetcher implements crawl.Fetcher by dispatching Meta.task to collect.Collector.
type Fetcher struct {
	Bridge
}

// Fetch runs search / detail / enrich against the bridged collector.
func (f Fetcher) Fetch(ctx context.Context, req crawl.FetchRequest) (*crawl.FetchResult, error) {
	if req.Job == nil {
		return nil, fmt.Errorf("crawler/goofish: nil job")
	}
	col, release, err := f.open(ctx, req.Session)
	if err != nil {
		return nil, err
	}
	if release != nil {
		defer release()
	}

	switch crawl.TaskOf(req.Job) {
	case crawl.TaskDetail:
		return f.fetchDetail(ctx, col, crawl.ItemID(req.Job))
	case crawl.TaskEnrich:
		raw := []byte("")
		if req.Job.Meta != nil {
			raw = []byte(req.Job.Meta[crawl.MetaItemsJSON])
		}
		return f.fetchEnrich(ctx, col, raw)
	default:
		return f.fetchSearch(ctx, col, req.Job)
	}
}

func (f Fetcher) fetchSearch(ctx context.Context, col collect.Collector, job *workpool.Job) (*crawl.FetchResult, error) {
	keyword := crawl.Keyword(job)
	if keyword == "" {
		return nil, fmt.Errorf("crawler/goofish: empty keyword")
	}
	q := collect.Query{Keyword: keyword, Pages: crawl.Pages(job)}
	if job != nil && job.Meta != nil {
		if v := job.Meta[radarstore.MetaKeyMinPrice]; v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q.MinPrice = &f
			}
		}
		if v := job.Meta[radarstore.MetaKeyMaxPrice]; v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q.MaxPrice = &f
			}
		}
	}
	items, err := col.Search(ctx, q)
	if err != nil {
		return riskOrErr(err)
	}
	return marshalResult(items)
}

func (f Fetcher) fetchDetail(ctx context.Context, col collect.Collector, itemID string) (*crawl.FetchResult, error) {
	if itemID == "" {
		return nil, fmt.Errorf("crawler/goofish: empty item_id")
	}
	items := []collect.Item{{ItemID: itemID}}
	if err := col.EnrichDetails(ctx, items, nil); err != nil {
		return riskOrErr(err)
	}
	return marshalResult(items)
}

func (f Fetcher) fetchEnrich(ctx context.Context, col collect.Collector, raw []byte) (*crawl.FetchResult, error) {
	var items []collect.Item
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		return marshalResult(items)
	}
	if err := col.EnrichDetails(ctx, items, nil); err != nil {
		return riskOrErr(err)
	}
	return marshalResult(items)
}

func marshalResult(items []collect.Item) (*crawl.FetchResult, error) {
	body, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	return &crawl.FetchResult{StatusCode: 200, Body: body}, nil
}

func riskOrErr(err error) (*crawl.FetchResult, error) {
	if err == nil {
		return nil, nil
	}
	hint, errType := classifyGoofish(err)
	// Always attach typed result so Risk can persist ErrType even when HintNone
	// (e.g. timeout/browser — may still cool via Classify fallback or skip cool).
	raw := &crawl.FetchResult{StatusCode: 0, RiskHint: hint, ErrType: errType}
	if hint != risk.HintNone {
		return raw, err
	}
	// Non-cool errors: still return typed raw so pipeline Risk.Handle can record
	// when ferr != nil (Handler no-ops cool if hint empty after classify).
	return raw, err
}
