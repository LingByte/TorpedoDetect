// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"errors"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{nil, HintNone},
		{errors.New("need captcha now"), HintRisk},
		{errors.New("goofish risk control triggered"), HintRisk},
		{errors.New("session not logged in"), HintAuth},
		{errors.New("rate limit exceeded"), HintRate},
		{errors.New("network timeout"), HintNone},
	}
	for _, tc := range cases {
		if got := Classify(tc.err); got != tc.want {
			t.Fatalf("%v: got %q want %q", tc.err, got, tc.want)
		}
	}
}
