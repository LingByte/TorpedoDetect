// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"math"
	"sort"

	"github.com/LingByte/TorpedoDetect/internal/models"
)

// PriceBandReport is supply/demand stats for one price band.
type PriceBandReport struct {
	MinPrice         float64 `json:"minPrice"`
	MaxPrice         float64 `json:"maxPrice"`
	Supply           int     `json:"supply"`
	WantMedian       float64 `json:"wantMedian"`
	PriceMedian      float64 `json:"priceMedian"`
	HeatMedian       float64 `json:"heatMedian"`
	OpportunityScore float64 `json:"opportunityScore"`
}

// MarketReport summarizes heat and opportunity for a keyword catalog slice.
type MarketReport struct {
	Keyword       string            `json:"keyword"`
	SampleSize    int               `json:"sampleSize"`
	PriceMedian   float64           `json:"priceMedian"`
	WantMedian    float64           `json:"wantMedian"`
	HeatMedian    float64           `json:"heatMedian"`
	HeatP90       float64           `json:"heatP90"`
	TopHeat       []models.Listing  `json:"topHeat"`
	PriceBands    []PriceBandReport `json:"priceBands"`
	BestBand      *PriceBandReport  `json:"bestBand,omitempty"`
	GeneratedNote string            `json:"generatedNote"`
}

// BuildMarketReport aggregates listings into heat + opportunity insights.
func BuildMarketReport(keyword string, listings []models.Listing, bandStep float64, topN int) MarketReport {
	if bandStep <= 0 {
		bandStep = 100
	}
	if topN <= 0 {
		topN = 10
	}
	rep := MarketReport{
		Keyword:       keyword,
		SampleSize:    len(listings),
		GeneratedNote: "高热榜按 Heat 排序；机会分 = 想要中位数 / (供给量 + 1)；热度 = 想要×3 + 浏览×0.1 + 收藏",
	}
	if len(listings) == 0 {
		return rep
	}

	prices := make([]float64, len(listings))
	wants := make([]float64, len(listings))
	heats := make([]float64, len(listings))
	for i, l := range listings {
		prices[i] = l.Price
		wants[i] = float64(l.WantCount)
		heats[i] = l.Heat
	}
	rep.PriceMedian = median(prices)
	rep.WantMedian = median(wants)
	rep.HeatMedian = median(heats)
	rep.HeatP90 = percentile(heats, 0.9)

	sorted := append([]models.Listing(nil), listings...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Heat > sorted[j].Heat })
	if len(sorted) > topN {
		sorted = sorted[:topN]
	}
	rep.TopHeat = sorted

	bands := map[int][]models.Listing{}
	for _, l := range listings {
		idx := int(math.Floor(l.Price / bandStep))
		bands[idx] = append(bands[idx], l)
	}
	keys := make([]int, 0, len(bands))
	for k := range bands {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	var best *PriceBandReport
	for _, k := range keys {
		group := bands[k]
		ps := make([]float64, len(group))
		ws := make([]float64, len(group))
		hs := make([]float64, len(group))
		for i, g := range group {
			ps[i] = g.Price
			ws[i] = float64(g.WantCount)
			hs[i] = g.Heat
		}
		wantMed := median(ws)
		band := PriceBandReport{
			MinPrice:         float64(k) * bandStep,
			MaxPrice:         float64(k+1) * bandStep,
			Supply:           len(group),
			WantMedian:       wantMed,
			PriceMedian:      median(ps),
			HeatMedian:       median(hs),
			OpportunityScore: wantMed / float64(len(group)+1),
		}
		rep.PriceBands = append(rep.PriceBands, band)
		if best == nil || band.OpportunityScore > best.OpportunityScore {
			cp := band
			best = &cp
		}
	}
	rep.BestBand = best
	return rep
}

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	m := len(cp) / 2
	if len(cp)%2 == 0 {
		return (cp[m-1] + cp[m]) / 2
	}
	return cp[m]
}

func percentile(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	if p <= 0 {
		return cp[0]
	}
	if p >= 1 {
		return cp[len(cp)-1]
	}
	idx := int(math.Ceil(p*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}
