package parse

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

// SellerListPage is one page of personal-page item cards.
type SellerListPage struct {
	Items         []goofish.Item
	TotalCount    int
	HasNext       bool
	NextPageNum   string
	NextPageModel string
	GroupID       int64
	GroupName     string
	Groups        []SellerItemGroup
}

// SellerItemGroup is a personal-page tab (综合/在售/已售出).
type SellerItemGroup struct {
	GroupID      int64
	GroupName    string
	ItemNumber   int
	DefaultGroup bool
}

// ParseSellerHead extracts a Seller from mtop.idle.web.user.page.head JSON.
func ParseSellerHead(raw []byte, sellerID string) (goofish.Seller, error) {
	raw = UnwrapJSONString(raw)
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return goofish.Seller{}, fmt.Errorf("invalid seller head json: %w", err)
	}
	ret := strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return goofish.Seller{}, err
	}
	root, err := decodeDataMap(env.Data)
	if err != nil {
		return goofish.Seller{}, err
	}
	if len(root) == 0 {
		return goofish.Seller{}, fmt.Errorf("%w: seller head empty (ret=%s)", goofish.ErrBizFail, ret)
	}

	out := goofish.Seller{
		SellerID:   strings.TrimSpace(sellerID),
		ProfileURL: "https://www.goofish.com/personal?userId=" + strings.TrimSpace(sellerID),
	}
	// 搜索 clickParam 里常是加密 seller_id；item.list 要数字 kcUserId，优先用头像接口返回的数字 ID。
	if bi, ok := root["baseInfo"].(map[string]any); ok {
		if kid := firstString(bi["kcUserId"], bi["userId"]); kid != "" {
			out.SellerID = kid
		}
	}
	module, _ := root["module"].(map[string]any)
	if module == nil {
		module = root
	}
	if base, ok := module["base"].(map[string]any); ok {
		out.Nick = firstString(base["displayName"], base["nick"], base["userNick"])
		out.Location = firstString(base["ipLocation"], base["city"], base["location"])
		out.Intro = firstString(base["introduction"], base["intro"], base["signature"])
		if av, ok := base["avatar"].(map[string]any); ok {
			out.Avatar = firstString(av["avatar"], av["url"], av["picUrl"])
		} else {
			out.Avatar = firstString(base["avatar"], base["avatarUrl"])
		}
		if strings.HasPrefix(out.Avatar, "//") {
			out.Avatar = "https:" + out.Avatar
		}
		out.CreditText = creditTextFromBase(base)
	}
	if social, ok := module["social"].(map[string]any); ok {
		out.Fans = firstInt(social["followers"], social["fans"], social["fansCount"])
		out.Following = firstInt(social["following"], social["followCount"])
	}
	if tabs, ok := module["tabs"].(map[string]any); ok {
		if item, ok := tabs["item"].(map[string]any); ok {
			out.ItemCount = firstInt(item["number"], item["count"])
		}
		if rate, ok := tabs["rate"].(map[string]any); ok {
			_ = rate // reserved
		}
	}
	if shop, ok := module["shop"].(map[string]any); ok && len(shop) > 0 {
		out.HasShop = true
		if out.Nick == "" {
			out.Nick = firstString(shop["shopName"], shop["name"])
		}
	}
	if out.SoldCount == 0 {
		out.SoldCount = deepInt(root, "soldCount", "soldNum", "hasSold")
	}
	if out.SellerID == "" {
		return goofish.Seller{}, fmt.Errorf("%w: seller id missing", goofish.ErrBizFail)
	}
	if out.ProfileURL == "" || !strings.Contains(out.ProfileURL, out.SellerID) {
		out.ProfileURL = "https://www.goofish.com/personal?userId=" + out.SellerID
	}
	return out, nil
}

func creditTextFromBase(base map[string]any) string {
	var parts []string
	for _, key := range []string{"ylzTags", "creditTags", "tags", "labelList"} {
		raw, ok := base[key]
		if !ok || raw == nil {
			continue
		}
		switch t := raw.(type) {
		case []any:
			for _, el := range t {
				if m, ok := el.(map[string]any); ok {
					if s := firstString(m["text"], m["label"], m["name"]); s != "" {
						parts = append(parts, s)
					}
				} else if s := strings.TrimSpace(fmt.Sprint(el)); s != "" && !strings.HasPrefix(s, "map[") {
					parts = append(parts, s)
				}
			}
		case map[string]any:
			for k, v := range t {
				if b, ok := v.(bool); ok && b {
					parts = append(parts, k)
				}
			}
		}
	}
	return strings.Join(parts, " · ")
}

// ParseSellerItemList extracts cards from mtop.idle.web.xyh.item.list JSON.
func ParseSellerItemList(raw []byte, sellerID string) (SellerListPage, error) {
	raw = UnwrapJSONString(raw)
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return SellerListPage{}, fmt.Errorf("invalid seller list json: %w", err)
	}
	ret := strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return SellerListPage{}, err
	}
	root, err := decodeDataMap(env.Data)
	if err != nil {
		return SellerListPage{}, err
	}

	page := SellerListPage{
		TotalCount:    firstInt(root["totalCount"]),
		HasNext:       truthy(root["nextPage"]),
		NextPageNum:   firstString(root["nextPageNum"]),
		NextPageModel: firstString(root["nextPageModel"]),
		Groups:        parseSellerGroups(root["itemGroupList"]),
	}
	cards, _ := root["cardList"].([]any)
	if cards == nil {
		cards, _ = root["items"].([]any)
	}
	out := make([]goofish.Item, 0, len(cards))
	for _, el := range cards {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		cardData, _ := m["cardData"].(map[string]any)
		if cardData == nil {
			cardData = m
		}
		it, ok := mapSellerCard(cardData, sellerID)
		if ok {
			out = append(out, it)
		}
	}
	page.Items = out
	return page, nil
}

func parseSellerGroups(raw any) []SellerItemGroup {
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]SellerItemGroup, 0, len(arr))
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		g := SellerItemGroup{
			GroupID:      int64(firstInt(m["groupId"])),
			GroupName:    firstString(m["groupName"], m["name"]),
			ItemNumber:   firstInt(m["itemNumber"], m["number"]),
			DefaultGroup: truthy(m["defaultGroup"]),
		}
		out = append(out, g)
	}
	return out
}

// PickOnSaleGroup returns the 在售 group when present.
func PickOnSaleGroup(groups []SellerItemGroup) (SellerItemGroup, bool) {
	for _, g := range groups {
		if strings.Contains(g.GroupName, "在售") {
			return g, true
		}
	}
	for _, g := range groups {
		if g.DefaultGroup {
			return g, true
		}
	}
	if len(groups) > 0 {
		return groups[0], true
	}
	return SellerItemGroup{}, false
}

func mapSellerCard(card map[string]any, sellerID string) (goofish.Item, bool) {
	detail, _ := card["detailParams"].(map[string]any)
	itemID := firstString(card["id"], card["itemId"], detail["itemId"])
	title := firstString(card["title"], detail["title"])
	if itemID == "" || title == "" {
		return goofish.Item{}, false
	}
	price := parsePrice(card["price"], card["soldPrice"], detail["soldPrice"], detail["price"])
	if price <= 0 {
		if pi, ok := card["priceInfo"].(map[string]any); ok {
			price = parsePrice(pi["price"], pi["soldPrice"])
		}
	}
	pic := ""
	if pi, ok := card["picInfo"].(map[string]any); ok {
		pic = firstString(pi["picUrl"], pi["url"])
	}
	if pic == "" {
		pic = firstString(card["picUrl"], card["majorPic"])
	}
	if strings.HasPrefix(pic, "//") {
		pic = "https:" + pic
	}
	want := firstInt(card["wantCnt"], card["wantNum"], detail["wantNum"])
	return goofish.Item{
		ItemID:     itemID,
		Title:      title,
		Price:      price,
		WantCount:  want,
		SellerID:   sellerID,
		ImageURL:   pic,
		ItemURL:    "https://www.goofish.com/item?id=" + itemID,
		Condition:  parseCondition(card["stuffStatus"], detail["stuffStatus"]),
		Location:   firstString(card["area"], card["city"], detail["city"]),
		SellerNick: firstString(card["userNick"], card["sellerNick"]),
	}, true
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "yes"
	case float64:
		return t != 0
	case int:
		return t != 0
	default:
		return false
	}
}
