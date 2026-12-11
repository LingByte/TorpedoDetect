// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"testing"
	"time"
)

func TestSessionStatusLeaseable(t *testing.T) {
	if !SessionStatusReady.Leaseable() {
		t.Fatal("ready should be leaseable")
	}
	for _, st := range []SessionStatus{
		SessionStatusUnknown, SessionStatusBusy, SessionStatusNeedLogin,
		SessionStatusNeedVerify, SessionStatusCooldown, SessionStatusDisabled, SessionStatusError,
	} {
		if st.Leaseable() {
			t.Fatalf("%s should not be leaseable", st)
		}
	}
}

func TestApplyHealthDerivesStatus(t *testing.T) {
	s := &Session{Status: SessionStatusUnknown, Enabled: true}
	s.ApplyHealth(true, true, false, false, "", time.Time{}, "u1", "nick", "")
	if s.Status != SessionStatusReady || !s.LoggedIn || s.PlatformUserID != "u1" {
		t.Fatalf("%+v", s)
	}

	s.ApplyHealth(true, true, true, false, "https://v", time.Time{}, "", "", "")
	if s.Status != SessionStatusNeedVerify || s.VerifyURL != "https://v" {
		t.Fatalf("%+v", s)
	}

	until := time.Now().Add(time.Hour)
	s.ApplyHealth(true, true, false, true, "", until, "", "", "")
	if s.Status != SessionStatusCooldown || s.CooldownUntil == nil {
		t.Fatalf("%+v", s)
	}

	s.Status = SessionStatusBusy
	s.ApplyHealth(false, true, false, false, "", time.Time{}, "", "", "")
	if s.Status != SessionStatusBusy {
		t.Fatal("busy must not be overwritten by health")
	}

	s.Status = SessionStatusDisabled
	s.ApplyHealth(true, true, false, false, "", time.Time{}, "", "", "")
	if s.Status != SessionStatusDisabled {
		t.Fatal("disabled must not be overwritten")
	}
}

func TestMarkBusyAndReady(t *testing.T) {
	s := &Session{Status: SessionStatusReady}
	s.MarkBusy()
	if s.Status != SessionStatusBusy || s.UseCount != 1 || s.LastUsedAt == nil {
		t.Fatalf("%+v", s)
	}
	s.MarkReady()
	if s.Status != SessionStatusReady {
		t.Fatal(s.Status)
	}
	s.Status = SessionStatusDisabled
	s.MarkReady()
	if s.Status != SessionStatusDisabled {
		t.Fatal("disabled stay disabled on MarkReady")
	}
}
