// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import "github.com/LingByte/TorpedoDetect/internal/radar/collect"

// Re-export collect types for convenience inside the radar package.
type (
	CollectedItem = collect.Item
	SearchQuery   = collect.Query
	Collector     = collect.Collector
)
