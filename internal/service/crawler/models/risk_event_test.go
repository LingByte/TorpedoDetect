// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"testing"
	"time"
)

func TestRiskEventAppendList(t *testing.T) {
	db := testDB(t)
	at := time.Now().UTC().Truncate(time.Millisecond)
	for i := 0; i < 3; i++ {
		row := &RiskEvent{
			SessionID:   "s1",
			JobID:       "j",
			Hint:        "risk",
			ErrType:     "captcha",
			Error:       "captcha",
			CoolUntil:   at.Add(15 * time.Minute),
			TriggeredAt: at.Add(time.Duration(i) * time.Millisecond),
			Platform:    "goofish",
		}
		if err := (RiskEvent{}).Append(db, row); err != nil {
			t.Fatal(err)
		}
		if row.EventID == "" || row.CoolForMS <= 0 {
			t.Fatalf("%+v", row)
		}
	}
	rows, err := (RiskEvent{}).ListBySessionID(db, "s1", 2)
	if err != nil || len(rows) != 2 || rows[0].ErrType != "captcha" {
		t.Fatalf("%+v %v", rows, err)
	}
	all, err := (RiskEvent{}).ListRecent(db, 10)
	if err != nil || len(all) < 3 {
		t.Fatal(all, err)
	}
	if err := (RiskEvent{}).Append(db, &RiskEvent{}); err != ErrRiskEventNotFound {
		t.Fatal(err)
	}
}
