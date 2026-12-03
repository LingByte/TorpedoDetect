// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

type coolSess struct {
	cooled string
	until  time.Time
}

func (c *coolSess) Acquire() (*Session, error) { return &Session{ID: "1"}, nil }
func (c *coolSess) Release(*Session)           {}
func (c *coolSess) Cool(id string, until time.Time) {
	c.cooled = id
	c.until = until
}
func (c *coolSess) CountEnabled() int   { return 1 }
func (c *coolSess) CountAvailable() int { return 1 }

func TestRiskBridgeAndNewDefaultRisk(t *testing.T) {
	c := &coolSess{}
	store := &risk.MemoryStore{}
	h := NewDefaultRiskWithStore(c, store)
	fixed := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if bridge, ok := h.(RiskBridge); ok {
		bridge.Inner.Now = func() time.Time { return fixed }
		h = bridge
	}
	_ = h.Handle(context.Background(), FetchRequest{
		Session: &Session{ID: "1", Meta: map[string]string{"platform": "goofish"}},
		Job:     &workpool.Job{ID: "job-1"},
	}, &FetchResult{RiskHint: risk.HintAuth, ErrType: risk.ErrTypeNotLoggedIn}, nil)
	if c.cooled != "1" || !c.until.Equal(fixed.Add(30*time.Minute)) {
		t.Fatalf("%s %v", c.cooled, c.until)
	}
	if len(store.Events) != 1 || store.Events[0].JobID != "job-1" || store.Events[0].ErrType != risk.ErrTypeNotLoggedIn {
		t.Fatalf("%+v", store.Events)
	}
	_ = NewDefaultRisk(c)
}
