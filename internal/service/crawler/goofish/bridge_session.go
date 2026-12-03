// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"errors"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

// ErrNoCollector is returned when CollectorFactory is unset or fails.
var ErrNoCollector = errors.New("crawler/goofish: no collector")

// CollectorFactory builds a collect.Collector for the leased crawler session.
// Caller typically wraps radar/goofish.Pool.Acquire → NewCollector → Release.
type CollectorFactory func(ctx context.Context, sess *crawl.Session) (collect.Collector, func(), error)

// Bridge holds the factory used by Fetcher.
type Bridge struct {
	Factory CollectorFactory
}

func (b Bridge) open(ctx context.Context, sess *crawl.Session) (collect.Collector, func(), error) {
	if b.Factory == nil {
		return nil, nil, ErrNoCollector
	}
	return b.Factory(ctx, sess)
}
