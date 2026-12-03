// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import "testing"

func TestJobStatusTerminal(t *testing.T) {
	cases := map[JobStatus]bool{
		JobPending: false, JobQueued: false, JobRunning: false, JobPaused: false,
		JobDone: true, JobFailed: true, JobCancelled: true, JobRejected: true,
		JobStatus("other"): false,
	}
	for st, want := range cases {
		if got := st.Terminal(); got != want {
			t.Fatalf("%s: got %v want %v", st, got, want)
		}
	}
}

func TestTaskErrorsDistinct(t *testing.T) {
	errs := []error{
		ErrTaskNotFound, ErrTaskNotPausable, ErrTaskNotResumable, ErrTaskNotCancellable,
		ErrWorkPaused, ErrOverflowFull, ErrQueueFull, ErrNotImplemented,
	}
	seen := map[string]bool{}
	for _, e := range errs {
		if e == nil || e.Error() == "" {
			t.Fatal("empty error")
		}
		if seen[e.Error()] {
			t.Fatalf("duplicate: %v", e)
		}
		seen[e.Error()] = true
	}
}
