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
	raw = unwrapJSONString(raw)
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return itemDetail{}, fmt.Errorf("invalid detail json: %w", err)
	}
	ret := strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return itemDetail{}, err
	}
	root, err := decodeDataMap(env.Data)
	if err != nil {
		return itemDetail{}, err
	}
	if len(root) == 0 {
		return itemDetail{}, fmt.Errorf("%w: detail data empty (ret=%s)", ErrBizFail, ret)
	}
	itemDO := findItemDO(root)
	if itemDO == nil {
		return itemDetail{}, fmt.Errorf("%w: itemDO missing keys=%v", ErrBizFail, mapKeys(root, 12))
	}

	out := itemDetail{
		WantCount:   firstInt(itemDO["wantCnt"], itemDO["wantNum"], itemDO["want"], root["wantCnt"]),
		BrowseCount: firstInt(itemDO["browseCnt"], itemDO["browseNum"], itemDO["viewCnt"], itemDO["pv"]),
		CollectCount: firstInt(itemDO["collectCnt"], itemDO["collectNum"], itemDO["favorCnt"], itemDO["favCnt"]),
		Title:       firstString(itemDO["title"]),
		Description: deepDesc(root, itemDO),
		Price:         parsePrice(itemDO["soldPrice"], itemDO["price"], itemDO["minPrice"]),
		OriginalPrice: parsePrice(itemDO["originalPrice"], itemDO["orgPrice"]),
		Condition:     firstString(itemDO["stuffStatus"], itemDO["stuffStatusStr"], fishLabel(itemDO, "成色")),
		Location:      firstString(itemDO["area"], itemDO["city"], itemDO["province"]),
		Category:      firstString(fmt.Sprint(itemDO["categoryId"]), itemDO["categoryName"]),
	}
	if out.WantCount == 0 {
		out.WantCount = deepInt(root, "wantCnt", "wantNum", "want")
	}
	if out.BrowseCount == 0 {
		out.BrowseCount = deepInt(root, "browseCnt", "browseNum", "viewCnt")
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
	if looksLikeItemDO(root) {
		return root
	}
	if itemDO, ok := root["itemDO"].(map[string]any); ok && looksLikeItemDO(itemDO) {
		return itemDO
	}
	// empty map still "exists" — treat as missing so caller can surface structure
	if itemDO, ok := root["itemDO"].(map[string]any); ok && itemDO != nil && len(itemDO) > 0 {
		return itemDO
	}
	if item, ok := root["item"].(map[string]any); ok {
		if found := findItemDO(item); found != nil {
			return found
		}
	}
	for _, key := range []string{"data", "open", "result", "model", "payload", "detail", "itemDetail"} {
		if nested, ok := root[key].(map[string]any); ok {
			if found := findItemDO(nested); found != nil {
				return found
			}
		}
	}
	// last resort: any nested map that looks like itemDO
	return findItemDODeep(root, 0)
}

func looksLikeItemDO(m map[string]any) bool {
	if m == nil || len(m) == 0 {
		return false
	}
	if _, ok := m["title"]; ok {
		return true
	}
	if _, ok := m["soldPrice"]; ok {
		return true
	}
	if _, ok := m["desc"]; ok {
		return true
	}
	if _, ok := m["imageInfos"]; ok {
		return true
	}
	if _, ok := m["wantCnt"]; ok {
		return true
	}
	if _, ok := m["itemId"]; ok && (m["price"] != nil || m["picUrl"] != nil) {
		return true
	}
	return false
}

func findItemDODeep(v any, depth int) map[string]any {
	if depth > 6 || v == nil {
		return nil
	}
	switch t := v.(type) {
	case map[string]any:
		if looksLikeItemDO(t) {
			return t
		}
		for _, child := range t {
			if found := findItemDODeep(child, depth+1); found != nil {
				return found
			}
		}
	case []any:
		for _, child := range t {
			if found := findItemDODeep(child, depth+1); found != nil {
				return found
			}
		}
	}
	return nil
}

func decodeDataMap(data json.RawMessage) (map[string]any, error) {
	data = bytesTrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return map[string]any{}, nil
	}
	data = unwrapJSONString(data)
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse detail data: %w", err)
	}
	return root, nil
}

// unwrapJSONString peels one layer when chromedp/mtop double-encodes JSON as a string.
func unwrapJSONString(raw []byte) []byte {
	raw = bytesTrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			s = strings.TrimSpace(s)
			if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
				return []byte(s)
			}
		}
	}
	return raw
}

func mapKeys(m map[string]any, limit int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func deepDesc(root, itemDO map[string]any) string {
	if s := cleanDesc(firstString(
		itemDO["desc"], itemDO["richTextDesc"], itemDO["itemDescStr"],
		itemDO["itemDesc"], itemDO["description"], itemDO["spuTextDesc"],
		itemDO["content"], itemDO["descText"], itemDO["descHtml"],
	)); s != "" {
		return s
	}
	return cleanDesc(findStringByKeys(root, 0, "desc", "richTextDesc", "itemDescStr", "itemDesc", "description", "descHtml"))
}

func deepInt(root map[string]any, keys ...string) int {
	return findIntByKeys(root, 0, keys...)
}

func findStringByKeys(v any, depth int, keys ...string) string {
	if depth > 7 || v == nil {
		return ""
	}
	switch t := v.(type) {
	case map[string]any:
		for _, k := range keys {
			if s := firstString(t[k]); s != "" {
				return s
			}
		}
		for _, child := range t {
			if s := findStringByKeys(child, depth+1, keys...); s != "" {
				return s
			}
		}
	case []any:
		for _, child := range t {
			if s := findStringByKeys(child, depth+1, keys...); s != "" {
				return s
			}
		}
	}
	return ""
}

func findIntByKeys(v any, depth int, keys ...string) int {
	if depth > 7 || v == nil {
		return 0
	}
	switch t := v.(type) {
	case map[string]any:
		if n := firstInt(valsForKeys(t, keys...)...); n > 0 {
			return n
		}
		for _, child := range t {
			if n := findIntByKeys(child, depth+1, keys...); n > 0 {
				return n
			}
		}
	case []any:
		for _, child := range t {
			if n := findIntByKeys(child, depth+1, keys...); n > 0 {
				return n
			}
		}
	}
	return 0
}

func valsForKeys(m map[string]any, keys ...string) []any {
	out := make([]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, m[k])
	}
	return out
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
