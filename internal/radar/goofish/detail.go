// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// itemDetail is the subset we persist from idle.pc.detail.
type itemDetail struct {
	WantCount     int
	BrowseCount   int
	CollectCount  int
	Title         string
	Description   string
	Price         float64
	OriginalPrice float64
	Condition     string
	Location      string
	SellerNick    string
	SellerID      string
	ImageURL      string
	ImageURLs     []string
	Category      string
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

// parseDetailEngagement extracts want/browse/collect (compat for tests).
func parseDetailEngagement(raw []byte) (want, browse, favor int, err error) {
	d, err := parseItemDetail(raw)
	if err != nil {
		return 0, 0, 0, err
	}
	return d.WantCount, d.BrowseCount, d.CollectCount, nil
}

// parseItemDetail extracts engagement + description/images from idle.pc.detail.
func parseItemDetail(raw []byte) (itemDetail, error) {
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return itemDetail{}, fmt.Errorf("invalid detail json: %w", err)
	}
	ret := strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return itemDetail{}, err
	}
	var root map[string]any
	if len(env.Data) == 0 {
		return itemDetail{}, nil
	}
	if err := json.Unmarshal(env.Data, &root); err != nil {
		return itemDetail{}, err
	}
	itemDO := findItemDO(root)
	if itemDO == nil {
		return itemDetail{}, nil
	}

	out := itemDetail{
		WantCount:    firstInt(itemDO["wantCnt"], itemDO["wantNum"], itemDO["want"]),
		BrowseCount:  firstInt(itemDO["browseCnt"], itemDO["browseNum"], itemDO["viewCnt"], itemDO["pv"]),
		CollectCount: firstInt(itemDO["collectCnt"], itemDO["collectNum"], itemDO["favorCnt"], itemDO["favCnt"]),
		Title:        firstString(itemDO["title"]),
		Description:  cleanDesc(firstString(itemDO["desc"], itemDO["richTextDesc"], itemDO["itemDescStr"])),
		Price:        parsePrice(itemDO["soldPrice"], itemDO["price"], itemDO["minPrice"]),
		OriginalPrice: parsePrice(itemDO["originalPrice"], itemDO["orgPrice"]),
		Condition:    firstString(itemDO["stuffStatus"], itemDO["stuffStatusStr"], fishLabel(itemDO, "成色")),
		Location:     firstString(itemDO["area"], itemDO["city"], itemDO["province"]),
		Category:     firstString(fmt.Sprint(itemDO["categoryId"]), itemDO["categoryName"]),
	}

	if seller, ok := root["sellerDO"].(map[string]any); ok {
		out.SellerNick = firstString(seller["nick"], seller["uniqueName"])
		out.SellerID = firstString(seller["sellerId"], fmt.Sprint(seller["userId"]))
		if out.Location == "" {
			out.Location = firstString(seller["city"], seller["publishCity"])
		}
	}
	if out.SellerNick == "" {
		out.SellerNick = firstString(itemDO["userNick"], itemDO["sellerNick"])
	}
	if out.SellerID == "" {
		out.SellerID = firstString(itemDO["userId"], itemDO["sellerId"])
	}

	out.ImageURLs = collectDetailImages(itemDO)
	if len(out.ImageURLs) > 0 {
		out.ImageURL = out.ImageURLs[0]
	} else {
		out.ImageURL = firstString(itemDO["picUrl"], itemDO["majorPic"])
		if strings.HasPrefix(out.ImageURL, "//") {
			out.ImageURL = "https:" + out.ImageURL
		}
	}
	return out, nil
}

func findItemDO(root map[string]any) map[string]any {
	if itemDO, ok := root["itemDO"].(map[string]any); ok && itemDO != nil {
		return itemDO
	}
	if item, ok := root["item"].(map[string]any); ok {
		if itemDO, ok := item["itemDO"].(map[string]any); ok && itemDO != nil {
			return itemDO
		}
		if _, ok := item["wantCnt"]; ok {
			return item
		}
	}
	if data, ok := root["data"].(map[string]any); ok {
		return findItemDO(data)
	}
	return nil
}

func collectDetailImages(itemDO map[string]any) []string {
	var out []string
	seen := map[string]struct{}{}
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if strings.HasPrefix(u, "//") {
			u = "https:" + u
		}
		if !strings.HasPrefix(u, "http") {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	if infos, ok := itemDO["imageInfos"].([]any); ok {
		for _, el := range infos {
			m, ok := el.(map[string]any)
			if !ok {
				continue
			}
			add(firstString(m["url"], m["picUrl"], m["img"]))
		}
	}
	if pics, ok := itemDO["images"].([]any); ok {
		for _, el := range pics {
			switch t := el.(type) {
			case string:
				add(t)
			case map[string]any:
				add(firstString(t["url"], t["picUrl"]))
			}
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func cleanDesc(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, `\n`, "\n")
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = strings.ReplaceAll(s, "</p>", "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	// collapse excess blank lines
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	r := []rune(s)
	if len(r) > 4000 {
		s = string(r[:4000]) + "…"
	}
	return strings.TrimSpace(s)
}

func fishLabel(itemDO map[string]any, needle string) string {
	for _, key := range []string{"itemLabelExtList", "labelList", "fishTags"} {
		raw, ok := itemDO[key]
		if !ok {
			continue
		}
		switch t := raw.(type) {
		case []any:
			for _, el := range t {
				text := fmt.Sprint(el)
				if strings.Contains(text, needle) {
					return strings.TrimSpace(text)
				}
				if m, ok := el.(map[string]any); ok {
					for _, v := range m {
						s := fmt.Sprint(v)
						if strings.Contains(s, needle) {
							return strings.TrimSpace(s)
						}
					}
				}
			}
		case map[string]any:
			for _, v := range t {
				s := fmt.Sprint(v)
				if strings.Contains(s, needle) {
					return strings.TrimSpace(s)
				}
			}
		}
	}
	return ""
}
