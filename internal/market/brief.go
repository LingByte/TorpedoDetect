// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package market

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/relay"
)

const opportunitySystemPrompt = `你是闲鱼卖家侧行情分析助手。根据给定的高热商品、价格带机会分、跨商家簇、商家脉搏与风险标签，输出 JSON（不要 Markdown）：
{
  "summary": "2-4句总述：当前最值得做的卖点与价位",
  "hotThemes": ["高热主题/卖点，3-6条，可引用输入中的标题黑话原文"],
  "recommendedBands": ["建议切入的价格带及理由，2-4条"],
  "risks": ["风险与红海信号，2-4条"],
  "actions": ["可执行下一步，3-5条，可含加订商家或晋升Watch"]
}
只基于输入数据推断，不要编造具体商品 ID；不要凭空发明未出现在输入里的黑话；面向卖家（卖什么/定哪档价），不是买家捡漏。`

type briefJSON struct {
	Summary          string   `json:"summary"`
	HotThemes        []string `json:"hotThemes"`
	RecommendedBands []string `json:"recommendedBands"`
	Risks            []string `json:"risks"`
	Actions          []string `json:"actions"`
}

// GenerateBrief builds MarketReport-backed OpportunityBrief via pkg/relay when AI enabled.
func GenerateBrief(ctx context.Context, aiCfg configs.AIConfig, rep MarketReport, riskTags []string) (models.BriefPayload, error) {
	out := models.BriefPayload{
		Scope:       rep.Scope,
		Enabled:     false,
		RiskTags:    riskTags,
		GeneratedAt: time.Now(),
	}
	client := NewRelayClient(aiCfg)
	if client == nil {
		out.Note = "AI 未启用：请在 configs 设置 ai.enabled=true 并配置 apiKey（或环境变量）"
		out.Summary = ruleFallbackSummary(rep, riskTags)
		out.HotThemes = themesFromTop(rep)
		out.Actions = []string{"确认扩订高脉搏商家", "将强簇黑话晋升为 Watch", "对 TopHeat 抽样补详情后重跑简报"}
		out.Risks = riskTags
		if rep.BestBand != nil {
			out.RecommendedBands = []string{
				fmt.Sprintf("%.0f-%.0f 机会分=%.2f 供给=%d", rep.BestBand.MinPrice, rep.BestBand.MaxPrice, rep.BestBand.OpportunityScore, rep.BestBand.Supply),
			}
		}
		return out, nil
	}

	model := ResolveAIModel(aiCfg)
	maxTok := 1200
	resp, err := client.Chat(ctx, &relay.ChatRequest{
		Model: model,
		System: opportunitySystemPrompt,
		Messages: []relay.Message{
			{Role: "user", Content: buildOpportunityUserPrompt(rep, riskTags)},
		},
		MaxTokens: &maxTok,
	})
	if err != nil {
		return out, fmt.Errorf("analyst chat: %w", err)
	}
	content := ""
	if len(resp.Choices) > 0 {
		content = fmt.Sprint(resp.Choices[0].Message.Content)
	}
	var parsed briefJSON
	if err := json.Unmarshal([]byte(stripCodeFence(content)), &parsed); err != nil {
		return out, fmt.Errorf("parse brief: %w", err)
	}
	out.Enabled = true
	out.Summary = strings.TrimSpace(parsed.Summary)
	out.HotThemes = parsed.HotThemes
	out.RecommendedBands = parsed.RecommendedBands
	out.Risks = parsed.Risks
	out.Actions = parsed.Actions
	out.Model = model
	return out, nil
}

func ruleFallbackSummary(rep MarketReport, riskTags []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "样本 %d；热度中位 %.1f；", rep.SampleSize, rep.HeatMedian)
	if rep.BestBand != nil {
		fmt.Fprintf(&b, "最佳机会带 %.0f-%.0f（机会分 %.2f）。", rep.BestBand.MinPrice, rep.BestBand.MaxPrice, rep.BestBand.OpportunityScore)
	}
	if len(rep.Clusters) > 0 {
		fmt.Fprintf(&b, "跨商强簇「%s」。", rep.Clusters[0].Term)
	}
	if len(riskTags) > 0 {
		fmt.Fprintf(&b, "风险：%s。", riskTags[0])
	}
	return b.String()
}

func themesFromTop(rep MarketReport) []string {
	var out []string
	for i, l := range rep.TopHeat {
		if i >= 5 {
			break
		}
		out = append(out, truncateRunes(l.Title, 40))
	}
	return out
}

func buildOpportunityUserPrompt(report MarketReport, riskTags []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "范围：%s\n样本：%d\n价格中位：%.0f\n想要中位：%.1f\n热度中位：%.1f\n热度P90：%.1f\n",
		report.Scope, report.SampleSize, report.PriceMedian, report.WantMedian, report.HeatMedian, report.HeatP90)
	if report.BestBand != nil {
		fmt.Fprintf(&b, "最佳机会带：%.0f-%.0f 供给=%d 想要中位=%.1f 机会分=%.2f\n",
			report.BestBand.MinPrice, report.BestBand.MaxPrice, report.BestBand.Supply,
			report.BestBand.WantMedian, report.BestBand.OpportunityScore)
	}
	b.WriteString("风险标签：\n")
	for _, t := range riskTags {
		fmt.Fprintf(&b, "- %s\n", t)
	}
	b.WriteString("跨商家簇：\n")
	for i, c := range report.Clusters {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&b, "- %s 商家数=%d 供给=%d 热度中位=%.1f\n", c.Term, c.MerchantCount, c.ListingCount, c.HeatMedian)
	}
	b.WriteString("商家脉搏：\n")
	for i, p := range report.MerchantPulse {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&b, "- %s(%s) 在售相关=%d 热度中位=%.1f\n", p.Nick, p.SellerID, p.ListingCount, p.HeatMedian)
	}
	b.WriteString("高热商品 Top：\n")
	for i, l := range report.TopHeat {
		if i >= 15 {
			break
		}
		fmt.Fprintf(&b, "- [%d] 价=%.0f 热度=%.1f 想要=%d 卖家=%s 标题=%s\n",
			i+1, l.Price, l.Heat, l.WantCount, l.SellerID, truncateRunes(l.Title, 60))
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
