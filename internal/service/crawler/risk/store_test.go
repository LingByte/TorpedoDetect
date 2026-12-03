// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStoreAppend(t *testing.T) {
	var m *MemoryStore
	_ = m.Append(context.Background(), Event{SessionID: "x"})

	m = &MemoryStore{}
	ev := Event{SessionID: "s", Hint: HintAuth, CoolFor: time.Minute, TriggeredAt: time.Now()}
	if err := m.Append(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if len(m.Events) != 1 || m.Events[0].Hint != HintAuth {
		t.Fatal(m.Events)
	}
}
