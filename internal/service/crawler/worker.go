// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// CrawlDeps are adapters used by the default crawl handler.
type CrawlDeps struct {
	Sessions SessionPool
	Proxies  ProxyPool
	Fetcher  Fetcher
	Parser   Parser
	Risk     RiskHandler
	Store    Store
	Deduper  Deduper
	Notifier Notifier
}

// NewCrawlHandler builds a workpool.TaskHandler via crawl.Pipeline.
func NewCrawlHandler(deps CrawlDeps) workpool.TaskHandler {
	return crawl.NewHandler(crawl.Deps{
		Sessions: deps.Sessions,
		Proxies:  deps.Proxies,
		Fetcher:  deps.Fetcher,
		Parser:   deps.Parser,
		Risk:     deps.Risk,
		Store:    deps.Store,
		Deduper:  deps.Deduper,
		Notifier: deps.Notifier,
	})
}
