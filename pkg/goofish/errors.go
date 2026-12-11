package goofish

import "errors"

var (
	ErrRiskControl    = errors.New("goofish: risk control; cool down before retry")
	ErrNeedCaptcha    = errors.New("goofish: human verification required")
	ErrRateLimited    = errors.New("goofish: rate limited")
	ErrSessionExpired = errors.New("goofish: session expired; login again")
	ErrTimeout        = errors.New("goofish: api timeout")
	ErrNotLoggedIn    = errors.New("goofish: not logged in")
	ErrBrowser        = errors.New("goofish: browser session error")
	ErrBizFail        = errors.New("goofish: business error")
	// ErrChromeRequired means no usable Chrome binary was found.
	ErrChromeRequired = errors.New("goofish: chrome required but unavailable")
	// ErrEnrichNotReady means detail enrich is not wired yet.
	ErrEnrichNotReady = errors.New("goofish: EnrichDetails not implemented yet")
)

// IsRiskErr reports captcha / rate-limit style errors.
func IsRiskErr(err error) bool {
	return errors.Is(err, ErrRiskControl) || errors.Is(err, ErrNeedCaptcha) || errors.Is(err, ErrRateLimited)
}
