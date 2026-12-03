// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// Options configures the crawl service / work pool.
type Options struct {
	Workers      int
	QueueSize    int
	OverflowSize int
	Admit        workpool.AdmitPolicy
	TickEvery    time.Duration
}

func (o Options) withDefaults() Options {
	if o.Workers < 1 {
		o.Workers = 1
	}
	if o.QueueSize < 1 {
		o.QueueSize = 32
	}
	if o.OverflowSize < 1 {
		o.OverflowSize = o.QueueSize
	}
	if o.Admit == "" {
		o.Admit = workpool.AdmitReject
	}
	return o
}
