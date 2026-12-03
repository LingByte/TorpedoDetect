// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import "time"

// Well-known risk hints written onto FetchResult.RiskHint.
const (
	HintNone = ""
	HintRisk = "risk" // captcha / risk-control
	HintAuth = "auth" // not logged in / session dead
	HintRate = "rate" // rate limited
)

// Policy maps hints to cooldown durations.
type Policy struct {
	// Default is used when hint is empty or unknown.
	Default time.Duration
	// ByHint overrides Default per hint key.
	ByHint map[string]time.Duration
}

// DefaultPolicy returns production-ish cool windows.
func DefaultPolicy() Policy {
	return Policy{
		Default: 5 * time.Minute,
		ByHint: map[string]time.Duration{
			HintRisk: 15 * time.Minute,
			HintAuth: 30 * time.Minute,
			HintRate: 10 * time.Minute,
		},
	}
}

// Duration returns the cooldown for a hint.
func (p Policy) Duration(hint string) time.Duration {
	if hint != "" && p.ByHint != nil {
		if d, ok := p.ByHint[hint]; ok && d > 0 {
			return d
		}
	}
	if p.Default > 0 {
		return p.Default
	}
	return 5 * time.Minute
}
