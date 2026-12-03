// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"testing"
	"time"
)

func TestPersistRoundTripAndClearNext(t *testing.T) {
	db := testDB(t)
	ent := &Entry{
		Spec: Spec{
			ID: "p1", Name: "n", Kind: KindInterval, Every: 5 * time.Second,
			Target: "t", Enabled: true, Miss: MissSkip, Meta: map[string]string{"a": "b"},
		},
		RunCount:  1,
		NextRunAt: time.Now().Add(time.Minute).UTC().Truncate(time.Second),
	}
	if err := saveEntry(db, ent); err != nil {
		t.Fatal(err)
	}
	list, err := loadAll(db)
	if err != nil || len(list) != 1 || list[0].Meta["a"] != "b" || list[0].Every != 5*time.Second {
		t.Fatalf("%+v %v", list, err)
	}

	ent.Enabled = false
	ent.NextRunAt = time.Time{}
	if err := saveEntry(db, ent); err != nil {
		t.Fatal(err)
	}
	list, _ = loadAll(db)
	if list[0].Enabled || !list[0].NextRunAt.IsZero() {
		t.Fatalf("cleared next: %+v", list[0])
	}

	if err := deleteEntry(db, "p1"); err != nil {
		t.Fatal(err)
	}
	// reuse id after hard delete
	ent2 := &Entry{Spec: Spec{ID: "p1", Kind: KindOnce, Target: "x", Enabled: true, MaxRuns: 1}}
	if err := saveEntry(db, ent2); err != nil {
		t.Fatal(err)
	}
}
