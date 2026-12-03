// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import "strings"

// Stable error-type codes persisted on risk events (platform-agnostic bucket).
const (
	ErrTypeNone           = ""
	ErrTypeCaptcha        = "captcha"
	ErrTypeRiskControl    = "risk_control"
	ErrTypeRateLimited    = "rate_limited"
	ErrTypeNotLoggedIn    = "not_logged_in"
	ErrTypeSessionExpired = "session_expired"
	ErrTypeTimeout        = "timeout"
	ErrTypeBizFail        = "biz_fail"
	ErrTypeBrowser        = "browser"
	ErrTypeNetwork        = "network"
	ErrTypeUnknown        = "unknown"
)

// ErrTypeFromHint picks a default type when only a cool hint is known.
func ErrTypeFromHint(hint string) string {
	switch hint {
	case HintRisk:
		return ErrTypeRiskControl
	case HintAuth:
		return ErrTypeNotLoggedIn
	case HintRate:
		return ErrTypeRateLimited
	default:
		return ErrTypeUnknown
	}
}

// ErrTypeFromMessage heuristically maps error text → ErrType (when no sentinel).
func ErrTypeFromMessage(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "captcha"), strings.Contains(m, "need_verify"), strings.Contains(m, "human verification"):
		return ErrTypeCaptcha
	case strings.Contains(m, "risk control"), strings.Contains(m, "goofish risk"):
		return ErrTypeRiskControl
	case strings.Contains(m, "rate limit"), strings.Contains(m, "traffic limited"), strings.Contains(m, "429"):
		return ErrTypeRateLimited
	case strings.Contains(m, "session expired"):
		return ErrTypeSessionExpired
	case strings.Contains(m, "not logged"), strings.Contains(m, "尚未登录"), strings.Contains(m, "open login"):
		return ErrTypeNotLoggedIn
	case strings.Contains(m, "timeout"):
		return ErrTypeTimeout
	case strings.Contains(m, "browser"):
		return ErrTypeBrowser
	case strings.Contains(m, "network"), strings.Contains(m, "connection"):
		return ErrTypeNetwork
	case strings.Contains(m, "business"):
		return ErrTypeBizFail
	default:
		return ErrTypeUnknown
	}
}

// ResolveErrType prefers explicit type, then error text, then hint.
func ResolveErrType(explicit string, err error, hint string) string {
	if explicit != "" {
		return explicit
	}
	if err != nil {
		if t := ErrTypeFromMessage(err.Error()); t != ErrTypeUnknown {
			return t
		}
	}
	if hint != HintNone {
		return ErrTypeFromHint(hint)
	}
	if err != nil {
		return ErrTypeUnknown
	}
	return ErrTypeNone
}
