package radar

import (
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/models"
)

func TestBuildMarketReportOpportunity(t *testing.T) {
	listings := []models.Listing{
		{Title: "a", Price: 50, WantCount: 100, Heat: 300},
		{Title: "b", Price: 60, WantCount: 80, Heat: 240},
		{Title: "c", Price: 500, WantCount: 5, Heat: 15},
		{Title: "d", Price: 520, WantCount: 4, Heat: 12},
		{Title: "e", Price: 540, WantCount: 3, Heat: 9},
	}
	rep := BuildMarketReport("键盘", listings, 100, 3)
	if rep.SampleSize != 5 {
		t.Fatalf("sample=%d", rep.SampleSize)
	}
	if rep.BestBand == nil {
		t.Fatal("expected best band")
	}
	// Low-price band has higher want / lower competition → higher opportunity.
	if rep.BestBand.MinPrice != 0 {
		t.Fatalf("expected best band around 0-100, got %+v", rep.BestBand)
	}
	if len(rep.TopHeat) != 3 {
		t.Fatalf("topHeat=%d", len(rep.TopHeat))
	}
}

func TestComputeHeat(t *testing.T) {
	h := models.ComputeHeat(10, 100, 5)
	if h != 10*3+100*0.1+5 {
		t.Fatalf("heat=%v", h)
	}
}
