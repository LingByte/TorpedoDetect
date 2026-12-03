// Copyright (c) 2026 lingbyte. All rights reserved.

// Package crawler is a standalone crawl service (v2).
//
// Layering:
//
//	Service / Scheduler → WorkPool → crawl.Pipeline
//	  → SessionPool / ProxyPool → Fetcher → Parser → Risk → Store
//
// Control plane (queue, schedule, persist) stays radar-free.
// Optional package goofish adapts internal/radar/goofish collectors;
// the browser kernel is not relocated into this tree yet.
package crawler
