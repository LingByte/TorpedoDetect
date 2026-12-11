// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package market

import "github.com/LingByte/TorpedoDetect/internal/models"

// AssessRisk returns rule-based risk tags for a market slice.
func AssessRisk(rep MarketReport, listings []models.Listing) []string {
	var tags []string
	if rep.SampleSize == 0 {
		return []string{"样本为空"}
	}

	// Dense supply in best band → 红海
	if rep.BestBand != nil && rep.BestBand.Supply >= 15 && rep.BestBand.OpportunityScore < 1 {
		tags = append(tags, "最佳价带供给过密（红海倾向）")
	}

	// High want with tiny browse → 刷想要嫌疑
	suspicious := 0
	for _, l := range listings {
		if l.WantCount >= 20 && l.BrowseCount > 0 && float64(l.WantCount) > float64(l.BrowseCount)*0.5 {
			suspicious++
		}
		if l.WantCount >= 30 && l.BrowseCount == 0 {
			suspicious++
		}
	}
	if suspicious >= 3 {
		tags = append(tags, "多条 Listing 想要/浏览比异常（刷热度嫌疑）")
	}

	// Many shop sellers in pulse
	shops := 0
	for _, p := range rep.MerchantPulse {
		_ = p
		shops++
	}
	if len(rep.MerchantPulse) >= 5 {
		tags = append(tags, "多商家同时在售同向货（竞争加剧）")
	}

	// Price concentration in low band only
	if rep.BestBand != nil && rep.BestBand.MaxPrice <= 100 && rep.HeatP90 < rep.HeatMedian*1.2 {
		tags = append(tags, "低价带热度分化弱（可能清货/通货）")
	}

	if len(tags) == 0 {
		tags = append(tags, "未见明显规则风险")
	}
	return tags
}
