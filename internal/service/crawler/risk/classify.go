// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import "strings"

// Classify maps a free-form error to a RiskHint when FetchResult has none.
// Keep this heuristic and platform-agnostic; adapters should set RiskHint explicitly when possible.
func Classify(err error) string {
	if err == nil {
		return HintNone
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "captcha"),
		strings.Contains(msg, "need_verify"),
		strings.Contains(msg, "risk control"),
		strings.Contains(msg, "goofish risk"):
		return HintRisk
	case strings.Contains(msg, "not logged"),
		strings.Contains(msg, "missing; open login"),
		strings.Contains(msg, "尚未登录"):
		return HintAuth
	case strings.Contains(msg, "rate limit"),
		strings.Contains(msg, "too many"),
		strings.Contains(msg, "429"):
		return HintRate
	default:
		return HintNone
	}
}
