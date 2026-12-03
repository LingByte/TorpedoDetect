// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import "testing"

func TestNoopProxyPool(t *testing.T) {
	var p NoopProxyPool
	px, err := p.Acquire()
	if err != nil || px.ID != "direct" {
		t.Fatalf("%v %v", px, err)
	}
	p.Release(px)
	if p.CountEnabled() != 1 {
		t.Fatal()
	}
}

func TestMemoryProxyPool(t *testing.T) {
	p := NewMemoryProxyPool(
		Proxy{ID: "a", Enabled: true},
		Proxy{ID: "", Enabled: true},
		Proxy{ID: "b", Enabled: false},
	)
	if p.CountEnabled() != 1 {
		t.Fatalf("%d", p.CountEnabled())
	}
	a, err := p.Acquire()
	if err != nil || a.ID != "a" {
		t.Fatalf("%v %v", a, err)
	}
	if _, err := p.Acquire(); err != ErrNoProxy {
		t.Fatalf("%v", err)
	}
	p.Release(a)
	p.Release(nil)
	a2, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	_ = a2

	empty := NewMemoryProxyPool()
	if _, err := empty.Acquire(); err != ErrNoProxy {
		t.Fatal(err)
	}
}
