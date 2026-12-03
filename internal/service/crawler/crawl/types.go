// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// Item is a normalized crawl result before persistence.
type Item struct {
	ID        string
	URL       string
	Title     string
	Payload   map[string]any
	RawRef    string
	FetchedAt time.Time
}

// Session describes an identity used for outbound crawl.
type Session struct {
	ID        string
	Enabled   bool
	Available bool
	CoolUntil time.Time
	Meta      map[string]string
}

// Proxy is an outbound egress endpoint.
type Proxy struct {
	ID      string
	URL     string
	Enabled bool
	Meta    map[string]string
}

// FetchRequest is handed to a Fetcher after a session/proxy is acquired.
type FetchRequest struct {
	Job     *workpool.Job
	Session *Session
	Proxy   *Proxy
}

// FetchResult is raw material from the network / browser.
type FetchResult struct {
	StatusCode int
	Body       []byte
	Headers    map[string]string
	FinalURL   string
	RiskHint   string // cool bucket: risk|auth|rate
	ErrType    string // stable code: captcha|risk_control|not_logged_in|…
}

// SessionPool leases crawl identities to workers.
type SessionPool interface {
	Acquire() (*Session, error)
	Release(*Session)
	Cool(id string, until time.Time)
	CountEnabled() int
	CountAvailable() int
}

// ProxyPool leases egress endpoints.
type ProxyPool interface {
	Acquire() (*Proxy, error)
	Release(*Proxy)
	CountEnabled() int
}

// Fetcher pulls bytes / DOM for a job.
type Fetcher interface {
	Fetch(ctx context.Context, req FetchRequest) (*FetchResult, error)
}

// Parser turns a fetch result into normalized items.
type Parser interface {
	Parse(ctx context.Context, job *workpool.Job, raw *FetchResult) ([]Item, error)
}

// RiskHandler reacts to upstream blocks.
type RiskHandler interface {
	Handle(ctx context.Context, req FetchRequest, raw *FetchResult, err error) error
}

// Store persists crawl items.
type Store interface {
	SaveItems(ctx context.Context, job *workpool.Job, items []Item) error
	SaveJob(ctx context.Context, job *workpool.Job) error
}

// Notifier pushes side effects.
type Notifier interface {
	Notify(ctx context.Context, job *workpool.Job, items []Item) error
}

// Deduper filters already-seen items.
type Deduper interface {
	FilterNew(ctx context.Context, items []Item) ([]Item, error)
}
