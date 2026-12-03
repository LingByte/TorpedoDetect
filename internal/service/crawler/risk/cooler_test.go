// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"testing"
	"time"
)

func TestMemoryCooler(t *testing.T) {
	var m *MemoryCooler
	m.Cool("x", time.Now()) // nil-safe

	m = &MemoryCooler{}
	until := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	m.Cool("s1", until)
	if got := m.Until["s1"]; !got.Equal(until) {
		t.Fatalf("%v", got)
	}
	m.Cool("", until)
	if _, ok := m.Until[""]; ok {
		t.Fatal("empty id")
	}
}
