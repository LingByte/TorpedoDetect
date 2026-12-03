// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import "time"

// Cooler marks a session unavailable until a deadline.
type Cooler interface {
	Cool(id string, until time.Time)
}

// MemoryCooler is an in-memory Cooler for tests and simple pools.
type MemoryCooler struct {
	Until map[string]time.Time
}

// Cool implements Cooler.
func (m *MemoryCooler) Cool(id string, until time.Time) {
	if m == nil || id == "" {
		return
	}
	if m.Until == nil {
		m.Until = map[string]time.Time{}
	}
	m.Until[id] = until
}
