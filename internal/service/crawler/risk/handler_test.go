// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestHandlerApplyCoolAndPersistType(t *testing.T) {
	cooler := &MemoryCooler{}
	store := &MemoryStore{}
	fixed := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	h := Handler{Cooler: cooler, Policy: DefaultPolicy(), Store: store, Now: func() time.Time { return fixed }}

	_ = h.Apply(context.Background(), Incident{SessionID: "1", Hint: HintRisk, ErrType: ErrTypeCaptcha, JobID: "j1"})
	if !cooler.Until["1"].Equal(fixed.Add(15 * time.Minute)) {
		t.Fatal(cooler.Until["1"])
	}
	if store.Events[0].ErrType != ErrTypeCaptcha || store.Events[0].Hint != HintRisk {
		t.Fatalf("%+v", store.Events[0])
	}

	// timeout: persist type, no cool
	cooler2 := &MemoryCooler{}
	store2 := &MemoryStore{}
	h2 := NewHandler(cooler2).WithStore(store2)
	h2.Now = func() time.Time { return fixed }
	_ = h2.Apply(context.Background(), Incident{
		SessionID: "t", ErrType: ErrTypeTimeout, Err: errors.New("goofish api timeout"),
	})
	if _, ok := cooler2.Until["t"]; ok {
		t.Fatal("timeout should not cool")
	}
	if len(store2.Events) != 1 || store2.Events[0].ErrType != ErrTypeTimeout || store2.Events[0].CoolFor != 0 {
		t.Fatalf("%+v", store2.Events)
	}
}

func TestHandlerNilSession(t *testing.T) {
	h := Handler{Cooler: &MemoryCooler{}, Store: &MemoryStore{}}
	if err := h.Apply(context.Background(), Incident{Hint: HintRisk}); err != nil {
		t.Fatal(err)
	}
}
