package parse

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

// ItemDetail is the subset extracted from idle.pc.detail.
type ItemDetail struct {
	WantCount    int
	BrowseCount  int
	CollectCount int
	Title        string
	Description  string
	Price        float64
	Condition    string
	Location     string
	SellerNick   string
	SellerID     string
	ImageURL     string
	ImageURLs    []string
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

// ParseItemDetail extracts engagement + description/images from detail mtop JSON.
func ParseItemDetail(raw []byte) (ItemDetail, error) {
	raw = UnwrapJSONString(raw)
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return ItemDetail{}, fmt.Errorf("invalid detail json: %w", err)
	}
	ret := strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return ItemDetail{}, err
	}
	root, err := decodeDataMap(env.Data)
	if err != nil {
		return ItemDetail{}, err
	}
	if len(root) == 0 {
		return ItemDetail{}, fmt.Errorf("%w: detail data empty (ret=%s)", goofish.ErrBizFail, ret)
	}
	itemDO := findItemDO(root)
	if itemDO == nil {
		return ItemDetail{}, fmt.Errorf("%w: itemDO missing", goofish.ErrBizFail)
	}

	out := ItemDetail{
		WantCount:    firstInt(itemDO["wantCnt"], itemDO["wantNum"], itemDO["want"], root["wantCnt"]),
		BrowseCount:  firstInt(itemDO["browseCnt"], itemDO["browseNum"], itemDO["viewCnt"], itemDO["pv"]),
		CollectCount: firstInt(itemDO["collectCnt"], itemDO["collectNum"], itemDO["favorCnt"], itemDO["favCnt"]),
		Title:        firstString(itemDO["title"]),
		Description:  deepDesc(root, itemDO),
		Price:        parsePrice(itemDO["soldPrice"], itemDO["price"], itemDO["minPrice"]),
		Condition:    parseCondition(itemDO["stuffStatus"], itemDO["stuffStatusStr"], fishLabel(itemDO, "成色")),
		Location:     firstString(itemDO["area"], itemDO["city"], itemDO["province"]),
	}
	if out.WantCount == 0 {
		out.WantCount = deepInt(root, "wantCnt", "wantNum", "want")
	}
	if out.BrowseCount == 0 {
		out.BrowseCount = deepInt(root, "browseCnt", "browseNum", "viewCnt")
	}
	if seller := findSellerDO(root); seller != nil {
		out.SellerNick = firstString(seller["nick"], seller["uniqueName"], seller["userNick"])
		out.SellerID = firstString(seller["sellerId"], seller["userId"])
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

// ApplyDetail merges detail fields into an Item.
func ApplyDetail(it *goofish.Item, d ItemDetail) {
	if d.WantCount > 0 {
		it.WantCount = d.WantCount
	}
	if d.BrowseCount > 0 {
		it.BrowseCount = d.BrowseCount
	}
	if d.CollectCount > 0 {
		it.CollectCount = d.CollectCount
	}
	if d.Title != "" {
		it.Title = d.Title
	}
	if d.Description != "" {
		it.Description = d.Description
	}
	if d.Price > 0 {
		it.Price = d.Price
	}
	if d.Condition != "" {
		it.Condition = d.Condition
	}
	if d.Location != "" {
		it.Location = d.Location
	}
	if d.SellerNick != "" {
		it.SellerNick = d.SellerNick
	}
	if d.SellerID != "" {
		it.SellerID = d.SellerID
	}
	if d.ImageURL != "" {
		it.ImageURL = d.ImageURL
	}
	if len(d.ImageURLs) > 0 {
		it.ImageURLs = d.ImageURLs
	}
}

func decodeDataMap(data json.RawMessage) (map[string]any, error) {
	data = UnwrapJSONString([]byte(strings.TrimSpace(string(data))))
	if len(data) == 0 || string(data) == "null" {
		return map[string]any{}, nil
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	// Some gateways nest again: {"data": "{...}"} or {"data":{...}}.
	if inner, ok := root["data"]; ok && len(root) <= 3 {
		switch t := inner.(type) {
		case string:
			if m, err := decodeDataMap(json.RawMessage(t)); err == nil && len(m) > 0 {
				return m, nil
			}
		case map[string]any:
			if looksLikeItemDO(t) || t["itemDO"] != nil || t["module"] != nil || t["cardList"] != nil || t["resultList"] != nil {
				return t, nil
			}
		}
	}
	return root, nil
}

func findSellerDO(root map[string]any) map[string]any {
	if seller, ok := root["sellerDO"].(map[string]any); ok && len(seller) > 0 {
		return seller
	}
	return findSellerDODeep(root, 0)
}

func findSellerDODeep(v any, depth int) map[string]any {
	if depth > 6 || v == nil {
		return nil
	}
	switch t := v.(type) {
	case map[string]any:
		if seller, ok := t["sellerDO"].(map[string]any); ok && len(seller) > 0 {
			return seller
		}
		for _, child := range t {
			if found := findSellerDODeep(child, depth+1); found != nil {
				return found
			}
		}
	case []any:
		for _, child := range t {
			if found := findSellerDODeep(child, depth+1); found != nil {
				return found
			}
		}
	}
	return nil
}

func findItemDO(root map[string]any) map[string]any {
	if looksLikeItemDO(root) {
		return root
	}
	if itemDO, ok := root["itemDO"].(map[string]any); ok && len(itemDO) > 0 {
		return itemDO
	}
	for _, key := range []string{"data", "item", "detail", "result", "model"} {
		if nested, ok := root[key].(map[string]any); ok {
			if found := findItemDO(nested); found != nil {
				return found
			}
		}
	}
	return findItemDODeep(root, 0)
}

func looksLikeItemDO(m map[string]any) bool {
	if m == nil || len(m) == 0 {
		return false
	}
	_, hasTitle := m["title"]
	_, hasPrice := m["soldPrice"]
	_, hasDesc := m["desc"]
	_, hasWant := m["wantCnt"]
	return hasTitle || hasPrice || hasDesc || hasWant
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

func deepDesc(root, itemDO map[string]any) string {
	if s := cleanDesc(firstString(
		itemDO["desc"], itemDO["richTextDesc"], itemDO["itemDescStr"],
		itemDO["description"], itemDO["content"],
	)); s != "" {
		return s
	}
	return cleanDesc(findStringByKeys(root, 0, "desc", "richTextDesc", "description"))
}

func cleanDesc(s string) string {
	s = tagRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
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
		vals := make([]any, 0, len(keys))
		for _, k := range keys {
			vals = append(vals, t[k])
		}
		if n := firstInt(vals...); n > 0 {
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

// parseCondition extracts 成色 text; stuffStatus is often a map with valueText/text.
func parseCondition(vals ...any) string {
	for _, v := range vals {
		if s := conditionFromValue(v); s != "" {
			return s
		}
	}
	return ""
}

func conditionFromValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		s := strings.TrimSpace(t)
		if s == "" || strings.HasPrefix(s, "map[") {
			return ""
		}
		return s
	case map[string]any:
		if s := firstString(t["valueText"], t["text"], t["propertyText"], t["stuffStatusStr"]); s != "" {
			if s == "成色" {
				return firstString(t["valueText"], t["text"])
			}
			return s
		}
		return ""
	default:
		return ""
	}
}

func fishLabel(itemDO map[string]any, needle string) string {
	for _, key := range []string{"itemLabelExtList", "labelList", "fishTags", "stuffStatusTag", "r2Tags", "tip"} {
		raw, ok := itemDO[key]
		if !ok {
			continue
		}
		switch t := raw.(type) {
		case []any:
			for _, el := range t {
				if m, ok := el.(map[string]any); ok {
					if s := labelMapText(m, needle); s != "" {
						return s
					}
					continue
				}
				text := fmt.Sprint(el)
				if strings.Contains(text, needle) && !strings.HasPrefix(text, "map[") {
					return strings.TrimSpace(text)
				}
			}
		case map[string]any:
			if s := labelMapText(t, needle); s != "" {
				return s
			}
		case string:
			if strings.Contains(t, needle) {
				return strings.TrimSpace(t)
			}
		}
	}
	return ""
}

func labelMapText(m map[string]any, needle string) string {
	if s := conditionFromValue(m); s != "" && (strings.Contains(s, needle) || firstString(m["propertyText"]) == needle) {
		if firstString(m["propertyText"]) == needle || strings.Contains(firstString(m["properties"]), needle) {
			return firstString(m["valueText"], m["text"], s)
		}
		if strings.Contains(s, needle) {
			return s
		}
	}
	for _, v := range m {
		switch t := v.(type) {
		case string:
			if strings.Contains(t, needle) {
				return strings.TrimSpace(t)
			}
		case map[string]any:
			if s := labelMapText(t, needle); s != "" {
				return s
			}
		}
	}
	return ""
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
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	if infos, ok := itemDO["imageInfos"].([]any); ok {
		for _, el := range infos {
			if m, ok := el.(map[string]any); ok {
				add(firstString(m["url"], m["picUrl"], m["img"]))
			}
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
	add(firstString(itemDO["picUrl"], itemDO["majorPic"]))
	return out
}
