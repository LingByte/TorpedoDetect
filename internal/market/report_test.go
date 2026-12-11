// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package market

import (
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/models"
)

func TestBuildMarketReport_OpportunityScore(t *testing.T) {
	listings := []models.Listing{
		{Title: "a", Price: 50, WantCount: 10, Heat: 30, SellerID: "s1"},
		{Title: "b", Price: 60, WantCount: 8, Heat: 24, SellerID: "s1"},
		{Title: "c", Price: 250, WantCount: 2, Heat: 6, SellerID: "s2"},
	}
	rep := BuildMarketReport("test", listings, 100, 5)
	if rep.SampleSize != 3 {
		t.Fatalf("sample=%d", rep.SampleSize)
	}
	if rep.BestBand == nil {
		t.Fatal("expected best band")
	}
	if rep.BestBand.MinPrice != 0 {
		t.Fatalf("best min=%v want 0-100 band", rep.BestBand.MinPrice)
	}
	if len(rep.TopHeat) == 0 || rep.TopHeat[0].Heat < rep.TopHeat[len(rep.TopHeat)-1].Heat && len(rep.TopHeat) > 1 {
		// first should be highest heat
		if rep.TopHeat[0].Heat != 30 {
			t.Fatalf("top heat=%v", rep.TopHeat[0].Heat)
		}
	}
}
