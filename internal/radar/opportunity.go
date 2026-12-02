// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/ai"
)

// OpportunityBrief is the seller-side AI conclusion.
type OpportunityBrief struct {
	Enabled          bool      `json:"enabled"`
	Summary          string    `json:"summary"`
	HotThemes        []string  `json:"hotThemes"`
	RecommendedBands []string  `json:"recommendedBands"`
	Risks            []string  `json:"risks"`
	Actions          []string  `json:"actions"`
	Model            string    `json:"model,omitempty"`
	GeneratedAt      time.Time `json:"generatedAt,omitempty"`
	Note             string    `json:"note,omitempty"`
}

// OpportunityBriefResult pairs rule report with AI brief.
type OpportunityBriefResult struct {
	Report MarketReport     `json:"report"`
	Brief  OpportunityBrief `json:"brief"`
}

type briefJSON struct {
	Summary          string   `json:"summary"`
	HotThemes        []string `json:"hotThemes"`
	RecommendedBands []string `json:"recommendedBands"`
	Risks            []string `json:"risks"`
	Actions          []string `json:"actions"`
}

const opportunitySystemPrompt = `你是闲鱼卖家侧行情分析助手。根据给定的高热商品与价格带机会分，输出 JSON（不要 Markdown）：
{
  "summary": "2-4句总述：当前关键词下最值得做的卖点与价位",
  "hotThemes": ["高热主题/卖点，3-6条"],
  "recommendedBands": ["建议切入的价格带及理由，2-4条"],
  "risks": ["风险与红海信号，2-4条"],
  "actions": ["可执行下一步，3-5条"]
}
只基于输入数据推断，不要编造具体商品 ID；面向卖家（卖什么/定哪档价），不是买家捡漏。`

// OpportunityBriefForKeyword builds MarketReport then optionally calls AI.
func (s *Service) OpportunityBriefForKeyword(ctx context.Context, keyword string, limit, topN int, aiCfg configs.AIConfig) (OpportunityBriefResult, error) {
	if topN <= 0 {
		topN = 15
	}
	if limit <= 0 {
		limit = 500
	}
	rep, err := s.buildReport(ctx, keyword, limit, topN)
	if err != nil {
		return OpportunityBriefResult{Report: MarketReport{Keyword: keyword}}, err
	}
	out := OpportunityBriefResult{Report: rep}

	client, err := ai.NewClient(aiCfg)
	if err != nil {
		out.Brief = OpportunityBrief{
			Enabled: false,
			Note:    "AI 未启用：请在 configs 中设置 ai.enabled=true 并配置 apiKey（或环境变量 APP_AI_*）",
		}
		return out, nil
	}
	content, err := client.ChatJSON(ctx, opportunitySystemPrompt, buildOpportunityUserPrompt(rep))
	if err != nil {
		return out, fmt.Errorf("ai brief: %w", err)
	}
	var parsed briefJSON
	if err := json.Unmarshal([]byte(stripCodeFence(content)), &parsed); err != nil {
		return out, fmt.Errorf("parse brief: %w", err)
	}
	out.Brief = OpportunityBrief{
		Enabled:          true,
		Summary:          strings.TrimSpace(parsed.Summary),
		HotThemes:        parsed.HotThemes,
		RecommendedBands: parsed.RecommendedBands,
		Risks:            parsed.Risks,
		Actions:          parsed.Actions,
		Model:            client.Model(),
		GeneratedAt:      time.Now(),
	}
	return out, nil
}

func (s *Service) buildReport(ctx context.Context, keyword string, limit, topN int) (MarketReport, error) {
	if s.db == nil {
		return MarketReport{Keyword: keyword}, fmt.Errorf("database not configured")
	}
	var listings []models.Listing
	q := s.db.WithContext(ctx).Model(&models.Listing{})
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("keyword LIKE ? OR title LIKE ?", like, like)
	}
	if err := q.Order("heat DESC").Limit(limit).Find(&listings).Error; err != nil {
		return MarketReport{Keyword: keyword}, err
	}
	return BuildMarketReport(keyword, listings, defaultBandStep, topN), nil
}

func buildOpportunityUserPrompt(report MarketReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "关键词：%s\n样本：%d\n价格中位：%.0f\n想要中位：%.1f\n热度中位：%.1f\n热度P90：%.1f\n",
		report.Keyword, report.SampleSize, report.PriceMedian, report.WantMedian, report.HeatMedian, report.HeatP90)
	if report.BestBand != nil {
		fmt.Fprintf(&b, "最佳机会带：%.0f-%.0f 供给=%d 想要中位=%.1f 机会分=%.2f\n",
			report.BestBand.MinPrice, report.BestBand.MaxPrice, report.BestBand.Supply,
			report.BestBand.WantMedian, report.BestBand.OpportunityScore)
	}
	b.WriteString("高热商品 Top：\n")
	for i, l := range report.TopHeat {
		if i >= 15 {
			break
		}
		fmt.Fprintf(&b, "- [%d] 价=%.0f 热度=%.1f 想要=%d 标题=%s\n",
			i+1, l.Price, l.Heat, l.WantCount, truncateRunes(l.Title, 60))
	}
	b.WriteString("价格带（按机会分）：\n")
	bands := append([]PriceBandReport(nil), report.PriceBands...)
	for i := 0; i < len(bands); i++ {
		for j := i + 1; j < len(bands); j++ {
			if bands[j].OpportunityScore > bands[i].OpportunityScore {
				bands[i], bands[j] = bands[j], bands[i]
			}
		}
	}
	limit := 8
	if len(bands) < limit {
		limit = len(bands)
	}
	for i := 0; i < limit; i++ {
		pb := bands[i]
		fmt.Fprintf(&b, "- %.0f-%.0f 供给=%d 想要中位=%.1f 机会分=%.2f\n",
			pb.MinPrice, pb.MaxPrice, pb.Supply, pb.WantMedian, pb.OpportunityScore)
	}
	return b.String()
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
