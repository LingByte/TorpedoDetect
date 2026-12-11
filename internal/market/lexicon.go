// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package market

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/relay"
	"gorm.io/gorm"
)

const lexiconExtractSystemPrompt = `你是闲鱼二手商品标题分析助手。从给定标题列表中抽取「词网」词条：品类、品牌、型号、黑话/圈内叫法、可复用的搜索关键词。
硬性输出格式（违反即失败）：
- 只输出一行合法 JSON 对象，形如 {"terms":["词1","词2"]}
- 禁止 Markdown、编号列表、解释、前后缀文字
内容规则：
- 每条 2–12 字；保留原文黑话（如「哈基米」），不要翻译成书面语
- 英文品牌/型号保留整词（如 Seedance），不要拆字母
- 去掉交易套话：包邮、急出、全新、二手、正品、便宜、自用、闲置、转让、不退不换、数量有限 等
- 不要纯数字、不要单字、不要重复
- 单批最多 40 个独特词条，优先高频、可横向搜索的词`

var lexiconStop = map[string]struct{}{
	"包邮": {}, "全新": {}, "二手": {}, "正品": {}, "急出": {}, "出": {}, "转": {},
	"便宜": {}, "便宜出": {}, "自用": {}, "闲置": {}, "转让": {}, "出售": {},
	"的": {}, "了": {}, "和": {}, "是": {}, "在": {}, "有": {}, "我": {},
	"不退": {}, "不换": {}, "不退不换": {}, "退不": {}, "退不换": {},
	"直接": {}, "数量": {}, "有限": {}, "数量有限": {},
}

// 一页搜索约 30 条；整批一次请求，避免逐商品打模型。
const lexiconAIBatchSize = 40

// ExtractTerms is the offline fallback tokenizer when AI is off or fails.
// Prefer ExtractTermsAI / IngestTitles with AI enabled in production.
func ExtractTerms(title string) []string {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	seen := map[string]struct{}{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		n := utf8.RuneCountInString(s)
		if n < 2 || n > 12 {
			return
		}
		if isNoiseTerm(s) {
			return
		}
		if _, stop := lexiconStop[s]; stop {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}

	var buf []rune
	var kind int // 0 none, 1 latin/digit, 2 han
	flush := func() {
		if len(buf) == 0 {
			kind = 0
			return
		}
		tok := string(buf)
		switch kind {
		case 1:
			if utf8.RuneCountInString(tok) >= 2 {
				add(tok)
			}
		case 2:
			add(tok)
			runes := buf
			if len(runes) >= 4 {
				for n := 2; n <= 3; n++ {
					for i := 0; i+n <= len(runes); i++ {
						add(string(runes[i : i+n]))
					}
				}
			}
		}
		buf = buf[:0]
		kind = 0
	}

	for _, r := range title {
		switch {
		case unicode.In(r, unicode.Han):
			if kind != 2 {
				flush()
				kind = 2
			}
			buf = append(buf, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if kind != 1 {
				flush()
				kind = 1
			}
			buf = append(buf, r)
		default:
			flush()
		}
	}
	flush()
	return out
}

func isNoiseTerm(s string) bool {
	allDigit := true
	allLatinShort := true
	for _, r := range s {
		if !unicode.IsDigit(r) {
			allDigit = false
		}
		if !unicode.IsLetter(r) || unicode.In(r, unicode.Han) {
			allLatinShort = false
		}
	}
	if allDigit {
		return true
	}
	if allLatinShort && utf8.RuneCountInString(s) <= 3 {
		return true
	}
	return false
}

func normalizeLexiconTerm(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "\"'`「」【】[]()（）")
	return strings.TrimSpace(s)
}

func filterLexiconTerms(terms []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, t := range terms {
		t = normalizeLexiconTerm(t)
		n := utf8.RuneCountInString(t)
		if n < 2 || n > 12 {
			continue
		}
		if isNoiseTerm(t) {
			continue
		}
		if _, stop := lexiconStop[t]; stop {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

type lexiconAIResp struct {
	Terms []string `json:"terms"`
}

// extractJSONBlob pulls the first {...} or [...] payload from mixed model text.
func extractJSONBlob(s string) string {
	s = strings.TrimSpace(s)
	startObj := strings.Index(s, "{")
	startArr := strings.Index(s, "[")
	start := -1
	open, close := byte('{'), byte('}')
	switch {
	case startObj >= 0 && (startArr < 0 || startObj < startArr):
		start = startObj
	case startArr >= 0:
		start, open, close = startArr, '[', ']'
	default:
		return s
	}
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if ch == '\\' {
				esc = true
				continue
			}
			if ch == '"' {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return s[start:]
}

// ParseLexiconAIContent parses model JSON into cleaned terms (exported for tests).
func ParseLexiconAIContent(content string) ([]string, error) {
	raw := stripCodeFence(content)
	if raw == "" {
		return nil, fmt.Errorf("empty lexicon ai content")
	}
	blob := extractJSONBlob(raw)
	var wrapped lexiconAIResp
	if err := json.Unmarshal([]byte(blob), &wrapped); err == nil && wrapped.Terms != nil {
		return filterLexiconTerms(wrapped.Terms), nil
	}
	var arr []string
	if err := json.Unmarshal([]byte(blob), &arr); err == nil {
		return filterLexiconTerms(arr), nil
	}
	// 宽松回退：按行 / 顿号 / 竖线切开（模型偶发不守 JSON）
	if loose := parseLooseLexiconLines(raw); len(loose) > 0 {
		return filterLexiconTerms(loose), nil
	}
	return nil, fmt.Errorf("parse lexicon ai json: %s", truncateRunes(raw, 80))
}

func parseLooseLexiconLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "0123456789.、)） ")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		for _, part := range strings.FieldsFunc(line, func(r rune) bool {
			return r == '|' || r == '｜' || r == '、' || r == ',' || r == '，' || r == ';' || r == '；'
		}) {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// ExtractTermsAI asks the configured LLM to extract LexiconTerm candidates from titles.
func ExtractTermsAI(ctx context.Context, client *relay.Client, model string, titles []string) ([]string, error) {
	if client == nil {
		return nil, fmt.Errorf("ai client nil")
	}
	clean := make([]string, 0, len(titles))
	for _, t := range titles {
		t = strings.TrimSpace(t)
		if t != "" {
			clean = append(clean, t)
		}
	}
	if len(clean) == 0 {
		return nil, nil
	}
	if model == "" {
		model = "MiniMax-M2.5"
	}
	var b strings.Builder
	b.WriteString("标题列表：\n")
	for i, t := range clean {
		fmt.Fprintf(&b, "%d. %s\n", i+1, truncateRunes(t, 80))
	}
	b.WriteString("\n请只回复 JSON：{\"terms\":[...]}")
	maxTok := 800
	temp := 0.2
	resp, err := client.Chat(ctx, &relay.ChatRequest{
		Model:       model,
		System:      lexiconExtractSystemPrompt,
		Temperature: &temp,
		Messages: []relay.Message{
			{Role: "user", Content: b.String()},
		},
		MaxTokens: &maxTok,
	})
	if err != nil {
		return nil, err
	}
	content := ""
	if len(resp.Choices) > 0 {
		content = fmt.Sprint(resp.Choices[0].Message.Content)
	}
	return ParseLexiconAIContent(content)
}

// IngestTitles bumps lexicon terms from listing titles.
// When AI is enabled, terms come from the LLM (batched); otherwise offline ExtractTerms.
func IngestTitles(ctx context.Context, db *gorm.DB, aiCfg configs.AIConfig, titles []string) (int, error) {
	return IngestTitlesTrack(ctx, db, aiCfg, titles, nil)
}

// IngestTitlesTrack same as IngestTitles but stamps track_id on new/empty terms.
func IngestTitlesTrack(ctx context.Context, db *gorm.DB, aiCfg configs.AIConfig, titles []string, trackID *uint) (int, error) {
	if len(titles) == 0 {
		return 0, nil
	}
	client := NewRelayClient(aiCfg)
	model := ResolveAIModel(aiCfg)
	source := "title_term"
	var terms []string

	if client != nil {
		source = "title_ai"
		seen := map[string]struct{}{}
		for i := 0; i < len(titles); i += lexiconAIBatchSize {
			end := i + lexiconAIBatchSize
			if end > len(titles) {
				end = len(titles)
			}
			batch, err := ExtractTermsAI(ctx, client, model, titles[i:end])
			if err != nil {
				// 单批失败则该批回退规则分词，不整批放弃
				for _, title := range titles[i:end] {
					for _, t := range ExtractTerms(title) {
						if _, ok := seen[t]; ok {
							continue
						}
						seen[t] = struct{}{}
						terms = append(terms, t)
					}
				}
				continue
			}
			for _, t := range batch {
				if _, ok := seen[t]; ok {
					continue
				}
				seen[t] = struct{}{}
				terms = append(terms, t)
			}
		}
	} else {
		seen := map[string]struct{}{}
		for _, title := range titles {
			for _, t := range ExtractTerms(title) {
				if _, ok := seen[t]; ok {
					continue
				}
				seen[t] = struct{}{}
				terms = append(terms, t)
			}
		}
	}

	n := 0
	for _, term := range terms {
		if err := (models.LexiconTerm{}).BumpTermTrack(db, term, source, trackID); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// AttachClusters fills MarketReport.Clusters from lexicon top terms vs listings.
func AttachClusters(rep *MarketReport, listings []models.Listing, terms []models.LexiconTerm, limit int) {
	if limit <= 0 {
		limit = 10
	}
	var clusters []ClusterReport
	for _, t := range terms {
		if len(clusters) >= limit {
			break
		}
		sellers := map[string]struct{}{}
		var heats, wants []float64
		count := 0
		for _, l := range listings {
			if !strings.Contains(l.Title, t.Term) {
				continue
			}
			count++
			heats = append(heats, l.Heat)
			wants = append(wants, float64(l.WantCount))
			if l.SellerID != "" {
				sellers[l.SellerID] = struct{}{}
			}
		}
		if count < 2 || len(sellers) < 1 {
			continue
		}
		clusters = append(clusters, ClusterReport{
			Term:          t.Term,
			ListingCount:  count,
			MerchantCount: len(sellers),
			HeatMedian:    median(heats),
			WantMedian:    median(wants),
		})
	}
	sortClusters(clusters)
	rep.Clusters = clusters
}

func sortClusters(c []ClusterReport) {
	for i := 0; i < len(c); i++ {
		for j := i + 1; j < len(c); j++ {
			if c[j].MerchantCount > c[i].MerchantCount ||
				(c[j].MerchantCount == c[i].MerchantCount && c[j].HeatMedian > c[i].HeatMedian) {
				c[i], c[j] = c[j], c[i]
			}
		}
	}
}
