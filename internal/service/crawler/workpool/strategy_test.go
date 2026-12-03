// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import "testing"

func TestAdmitPolicyNormalize(t *testing.T) {
	cases := map[AdmitPolicy]AdmitPolicy{
		AdmitReject:           AdmitReject,
		AdmitBlock:            AdmitBlock,
		AdmitOverflow:         AdmitOverflow,
		AdmitPolicy(""):       AdmitReject,
		AdmitPolicy("nope"):   AdmitReject,
		AdmitPolicy("REJECT"): AdmitReject, // case-sensitive → default
	}
	for in, want := range cases {
		if got := in.normalize(); got != want {
			t.Fatalf("%q → %q want %q", in, got, want)
		}
	}
}
