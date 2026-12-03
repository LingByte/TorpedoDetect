// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"testing"
	"time"
)

func TestDefaultPolicyDuration(t *testing.T) {
	p := DefaultPolicy()
	if p.Duration(HintRisk) != 15*time.Minute {
		t.Fatal(p.Duration(HintRisk))
	}
	if p.Duration(HintAuth) != 30*time.Minute {
		t.Fatal(p.Duration(HintAuth))
	}
	if p.Duration(HintRate) != 10*time.Minute {
		t.Fatal(p.Duration(HintRate))
	}
	if p.Duration("unknown") != 5*time.Minute {
		t.Fatal(p.Duration("unknown"))
	}
	if p.Duration(HintNone) != 5*time.Minute {
		t.Fatal(p.Duration(HintNone))
	}
}

func TestPolicyZeroFallsBack(t *testing.T) {
	p := Policy{}
	if p.Duration(HintRisk) != 5*time.Minute {
		t.Fatal(p.Duration(HintRisk))
	}
	p = Policy{Default: time.Minute, ByHint: map[string]time.Duration{HintRisk: 0}}
	if p.Duration(HintRisk) != time.Minute {
		t.Fatal("zero byHint should fall through to default")
	}
}
