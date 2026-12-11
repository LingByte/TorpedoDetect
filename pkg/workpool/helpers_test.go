// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMarshalPayloadAndTrimErr(t *testing.T) {
	raw, err := marshalPayload(nil)
	if err != nil || raw != nil {
		t.Fatal(raw, err)
	}
	raw, err = marshalPayload(json.RawMessage(`{"a":1}`))
	if err != nil || string(raw) != `{"a":1}` {
		t.Fatal(string(raw), err)
	}
	raw, err = marshalPayload([]byte(`x`))
	if err != nil || string(raw) != "x" {
		t.Fatal(string(raw))
	}
	raw, err = marshalPayload(`{"s":1}`)
	if err != nil || string(raw) != `{"s":1}` {
		t.Fatal(string(raw))
	}
	raw, err = marshalPayload(map[string]int{"n": 2})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]int
	_ = json.Unmarshal(raw, &m)
	if m["n"] != 2 {
		t.Fatal(m)
	}

	if trimErr("hi") != "hi" {
		t.Fatal()
	}
	long := make([]byte, 3000)
	for i := range long {
		long[i] = 'a'
	}
	out := trimErr(string(long))
	if utf8.RuneCountInString(out) != 2049 || !strings.HasSuffix(out, "…") { // 2048 runes + ellipsis
		t.Fatalf("runes=%d out_suffix=%q", utf8.RuneCountInString(out), out[len(out)-3:])
	}
	multi := strings.Repeat("你", 3000)
	out = trimErr(multi)
	if utf8.RuneCountInString(out) != 2049 || !strings.HasSuffix(out, "…") {
		t.Fatalf("cjk runes=%d", utf8.RuneCountInString(out))
	}
}

func TestSafeRunPanic(t *testing.T) {
	err := safeRun(func(ctx JobContext) error {
		panic("boom")
	}, &jobContext{})
	if err == nil || err.Error() == "" {
		t.Fatal(err)
	}
}

func TestNewInvalidOverflow(t *testing.T) {
	_, err := New(Config{Overflow: "nope", Handlers: map[string]Handler{"a": func(JobContext) error { return nil }}})
	if err == nil {
		t.Fatal("expected error")
	}
}
