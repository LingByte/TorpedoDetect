// Copyright (c) 2026 lingbyte. All rights reserved.

// Package workpool is a standalone work-pool foundation:
//
//	AdmitPolicy (reject|block|overflow) → ready/overflow queues →
//	goroutine Pool → TaskHandler, with pause/resume, position, and logs.
//
// Persistence uses *gorm.DB and crawler/models entity methods (no store interface).
// db may be nil for ephemeral in-process runs / unit tests.
package workpool
