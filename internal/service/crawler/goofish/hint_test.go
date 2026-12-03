// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"errors"
	"testing"

	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
)

func TestClassifyGoofish(t *testing.T) {
	cases := []struct {
		err          error
		wantHint     string
		wantErrType  string
	}{
		{nil, risk.HintNone, risk.ErrTypeNone},
		{radarGoofish.ErrNeedCaptcha, risk.HintRisk, risk.ErrTypeCaptcha},
		{radarGoofish.ErrRiskControl, risk.HintRisk, risk.ErrTypeRiskControl},
		{radarGoofish.ErrRateLimited, risk.HintRate, risk.ErrTypeRateLimited},
		{radarGoofish.ErrNotLoggedIn, risk.HintAuth, risk.ErrTypeNotLoggedIn},
		{radarGoofish.ErrSessionExpired, risk.HintAuth, risk.ErrTypeSessionExpired},
		{radarGoofish.ErrTimeout, risk.HintNone, risk.ErrTypeTimeout},
		{radarGoofish.ErrBrowser, risk.HintNone, risk.ErrTypeBrowser},
		{radarGoofish.ErrBizFail, risk.HintNone, risk.ErrTypeBizFail},
		{errors.New("rate limit exceeded"), risk.HintRate, risk.ErrTypeRateLimited},
	}
	for _, tc := range cases {
		h, et := classifyGoofish(tc.err)
		if h != tc.wantHint || et != tc.wantErrType {
			t.Fatalf("%v: hint=%q type=%q want %q/%q", tc.err, h, et, tc.wantHint, tc.wantErrType)
		}
		if hintFromGoofish(tc.err) != tc.wantHint {
			t.Fatal()
		}
	}
}
