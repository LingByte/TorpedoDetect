// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

// ErrNotImplemented marks stubs that still need a site adapter.
var ErrNotImplemented = crawl.ErrNotImplemented

// NoopFetcher rejects every fetch until a real adapter is plugged in.
type NoopFetcher = crawl.NoopFetcher

// NoopParser returns no items.
type NoopParser = crawl.NoopParser

// NoopStore discards persistence.
type NoopStore = crawl.NoopStore

// NoopNotifier discards notifications.
type NoopNotifier = crawl.NoopNotifier

// NoopDeduper passes all items through.
type NoopDeduper = crawl.NoopDeduper

// NewDefaultRisk builds a crawl.RiskHandler over a SessionPool.
func NewDefaultRisk(sessions SessionPool) RiskHandler {
	return crawl.NewDefaultRisk(sessions)
}
