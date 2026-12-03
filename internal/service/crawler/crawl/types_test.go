// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"testing"
	"time"
)

func TestCoreTypesZero(t *testing.T) {
	var item Item
	if item.ID != "" || !item.FetchedAt.IsZero() {
		t.Fatal(item)
	}
	s := Session{ID: "s", Enabled: true, CoolUntil: time.Now()}
	if !s.Enabled || s.ID != "s" {
		t.Fatal(s)
	}
	p := Proxy{ID: "p", Enabled: true}
	if p.ID != "p" || !p.Enabled {
		t.Fatal(p)
	}
	fr := FetchResult{StatusCode: 200, RiskHint: "risk"}
	if fr.StatusCode != 200 || fr.RiskHint != "risk" {
		t.Fatal(fr)
	}
	req := FetchRequest{Job: nil, Session: &s, Proxy: &p}
	if req.Session.ID != "s" {
		t.Fatal(req)
	}
}
