// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import "errors"

var (
	ErrRiskControl    = errors.New("goofish risk control triggered; cool down before retry")
	ErrNeedCaptcha    = errors.New("goofish requires human verification")
	ErrRateLimited    = errors.New("goofish traffic limited")
	ErrSessionExpired = errors.New("goofish session expired; please login again")
	ErrTimeout        = errors.New("goofish api timeout")
	ErrBizFail        = errors.New("goofish business error")
	// ErrNotLoggedIn is the sentinel; prefer UserMessage(err) for UI copy.
	ErrNotLoggedIn = errors.New("goofish session missing; open login window first")
	ErrBrowser     = errors.New("goofish browser session error")
)
