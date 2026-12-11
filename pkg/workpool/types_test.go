// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import "testing"

func TestStatusTerminalAndResumable(t *testing.T) {
	cases := []struct {
		s         Status
		terminal  bool
		resumable bool
	}{
		{StatusPending, false, true},
		{StatusRunning, false, true},
		{StatusFailed, false, true},
		{StatusSucceeded, true, false},
		{StatusDead, true, false},
		{StatusCancelled, true, false},
	}
	for _, tc := range cases {
		if tc.s.Terminal() != tc.terminal {
			t.Fatalf("%s Terminal=%v want %v", tc.s, tc.s.Terminal(), tc.terminal)
		}
		if tc.s.Resumable() != tc.resumable {
			t.Fatalf("%s Resumable=%v want %v", tc.s, tc.s.Resumable(), tc.resumable)
		}
	}
}

func TestFieldHelper(t *testing.T) {
	f := F("k", 42)
	if f.Key != "k" || f.Value != 42 {
		t.Fatalf("%+v", f)
	}
}
