// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

// Re-export crawl pipeline types for callers that import crawler root.
// SessionPool / ProxyPool stay in session.go / proxy.go (extra Snapshot helpers).
type (
	Item         = crawl.Item
	Session      = crawl.Session
	Proxy        = crawl.Proxy
	FetchRequest = crawl.FetchRequest
	FetchResult  = crawl.FetchResult
	Fetcher      = crawl.Fetcher
	Parser       = crawl.Parser
	RiskHandler  = crawl.RiskHandler
	Store        = crawl.Store
	Notifier     = crawl.Notifier
	Deduper      = crawl.Deduper
)

// HealthSnapshot is a lightweight control-plane view of the service.
type HealthSnapshot struct {
	Running         bool
	Paused          bool
	QueueLen        int
	QueueCap        int
	OverflowLen     int
	OverflowCap     int
	Workers         int
	WorkersAlive    int
	WorkersRunning  int
	WorkersWaiting  int
	SessionsEnabled int
	SessionsAvail   int
	ProxiesEnabled  int
	AdmitPolicy     string
}
