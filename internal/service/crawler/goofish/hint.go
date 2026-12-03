// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"errors"

	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
)

// classifyGoofish maps radar/goofish sentinels → cool hint + stable err type.
func classifyGoofish(err error) (hint, errType string) {
	if err == nil {
		return risk.HintNone, risk.ErrTypeNone
	}
	switch {
	case errors.Is(err, radarGoofish.ErrNeedCaptcha):
		return risk.HintRisk, risk.ErrTypeCaptcha
	case errors.Is(err, radarGoofish.ErrRiskControl):
		return risk.HintRisk, risk.ErrTypeRiskControl
	case errors.Is(err, radarGoofish.ErrRateLimited):
		return risk.HintRate, risk.ErrTypeRateLimited
	case errors.Is(err, radarGoofish.ErrNotLoggedIn):
		return risk.HintAuth, risk.ErrTypeNotLoggedIn
	case errors.Is(err, radarGoofish.ErrSessionExpired):
		return risk.HintAuth, risk.ErrTypeSessionExpired
	case errors.Is(err, radarGoofish.ErrTimeout):
		return risk.HintNone, risk.ErrTypeTimeout
	case errors.Is(err, radarGoofish.ErrBrowser):
		return risk.HintNone, risk.ErrTypeBrowser
	case errors.Is(err, radarGoofish.ErrBizFail):
		return risk.HintNone, risk.ErrTypeBizFail
	default:
		hint = risk.Classify(err)
		errType = risk.ResolveErrType("", err, hint)
		return hint, errType
	}
}

func hintFromGoofish(err error) string {
	h, _ := classifyGoofish(err)
	return h
}
