// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"errors"
	"testing"
)

func TestErrTypeFromHintAndMessage(t *testing.T) {
	if ErrTypeFromHint(HintRisk) != ErrTypeRiskControl {
		t.Fatal()
	}
	if ErrTypeFromMessage("need captcha") != ErrTypeCaptcha {
		t.Fatal()
	}
	if ErrTypeFromMessage("api timeout") != ErrTypeTimeout {
		t.Fatal()
	}
}

func TestResolveErrType(t *testing.T) {
	if ResolveErrType(ErrTypeCaptcha, nil, HintAuth) != ErrTypeCaptcha {
		t.Fatal("explicit wins")
	}
	if ResolveErrType("", errors.New("goofish requires human verification"), "") != ErrTypeCaptcha {
		t.Fatal("from message")
	}
	if ResolveErrType("", nil, HintRate) != ErrTypeRateLimited {
		t.Fatal("from hint")
	}
	if ResolveErrType("", errors.New("weird"), "") != ErrTypeUnknown {
		t.Fatal()
	}
	if ResolveErrType("", nil, "") != ErrTypeNone {
		t.Fatal()
	}
}
