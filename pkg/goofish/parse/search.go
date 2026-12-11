package parse

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

type mtopEnvelope struct {
	Ret  []string        `json:"ret"`
	Data json.RawMessage `json:"data"`
}

type searchData struct {
	ResultList []searchCard `json:"resultList"`
}

type searchCard struct {
	Data struct {
		Item struct {
			Main struct {
				ExContent  map[string]any `json:"exContent"`
				ClickParam struct {
					Args map[string]any `json:"args"`
				} `json:"clickParam"`
				TargetURL string `json:"targetUrl"`
			} `json:"main"`
		} `json:"item"`
	} `json:"data"`
}

// ParseSearchResponse converts an mtop search JSON payload into items.
// skipped is the count of cards that could not be mapped (shape drift).
func ParseSearchResponse(raw []byte) (items []goofish.Item, ret string, skipped int, err error) {
	raw = UnwrapJSONString(raw)
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", 0, fmt.Errorf("invalid mtop json: %w", err)
	}
	ret = strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return nil, ret, 0, err
	}
	var data searchData
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &data); err != nil {
			var alt struct {
				ResultList []searchCard `json:"resultList"`
			}
			if err2 := json.Unmarshal(env.Data, &alt); err2 != nil {
				return nil, ret, 0, fmt.Errorf("parse search data: %w", err)
			}
			data.ResultList = alt.ResultList
		}
	}
	out := make([]goofish.Item, 0, len(data.ResultList))
	for _, card := range data.ResultList {
		item, ok := mapCard(card)
		if ok {
			out = append(out, item)
			continue
		}
		skipped++
	}
	return out, ret, skipped, nil
}

func classifyRet(ret string) error {
	u := strings.ToUpper(ret)
	switch {
	case strings.Contains(u, "SUCCESS"):
		return nil
	case strings.Contains(u, "TIMEOUT"), strings.Contains(u, "接口超时"):
		return fmt.Errorf("%w: %s", goofish.ErrTimeout, ret)
	case strings.Contains(u, "RGV587_ERROR"), strings.Contains(u, "::SM"):
		return goofish.ErrRiskControl
	case strings.Contains(u, "USER_VALIDATE"), strings.Contains(u, "验证"):
		return goofish.ErrNeedCaptcha
	case strings.Contains(u, "TRAFFIC_LIMIT"):
		return goofish.ErrRateLimited
	case strings.Contains(u, "TOKEN_EXOIRED"), strings.Contains(u, "TOKEN_EXPIRED"),
		strings.Contains(u, "TOKEN_EMPTY"), strings.Contains(u, "SESSION"):
		return goofish.ErrSessionExpired
	case ret == "":
		return nil
	default:
		if strings.Contains(u, "FAIL") || strings.Contains(u, "ERROR") {
			return fmt.Errorf("%w: %s", goofish.ErrBizFail, ret)
		}
		return fmt.Errorf("%w: %s", goofish.ErrBizFail, ret)
	}
}

func mapCard(card searchCard) (goofish.Item, bool) {
	ex := card.Data.Item.Main.ExContent
	args := card.Data.Item.Main.ClickParam.Args
	if ex == nil {
		ex = map[string]any{}
	}
	if args == nil {
		args = map[string]any{}
	}

	itemID := firstString(ex["itemId"], args["id"], args["item_id"])
	title := firstString(ex["title"])
	if itemID == "" || title == "" {
		return goofish.Item{}, false
	}

	price := parsePrice(ex["price"], ex["soldPrice"], args["price"], args["soldPrice"])
	if price <= 0 {
		return goofish.Item{}, false
	}
	want := firstInt(
		args["wantNum"], args["wantCnt"], args["want"],
		ex["wantNum"], ex["wantCnt"], ex["want"],
		fishTagInt(ex, "想要"),
	)
	browse := firstInt(
		args["browseCnt"], args["browseNum"], args["viewCnt"],
		ex["browseCnt"], ex["browseNum"], fishTagInt(ex, "浏览"),
	)
	favor := firstInt(
		args["collectCnt"], args["collectNum"], args["favorCnt"],
		ex["collectCnt"], ex["collectNum"], fishTagInt(ex, "收藏"),
	)
	sellerID := firstString(args["seller_id"], ex["userId"])
	sellerNick := firstString(ex["userNickName"], ex["userNick"])
	area := firstString(ex["area"], ex["city"])
	condition := parseCondition(ex["stuffStatus"], ex["stuffStatusStr"], fishLabel(ex, "成色"))
	pic := firstString(ex["picUrl"], ex["pic_url"])
	if pic != "" && strings.HasPrefix(pic, "//") {
		pic = "https:" + pic
	}

	return goofish.Item{
		ItemID:       itemID,
		Title:        title,
		Price:        price,
		WantCount:    want,
		BrowseCount:  browse,
		CollectCount: favor,
		Location:     area,
		SellerNick:   sellerNick,
		SellerID:     sellerID,
		ImageURL:     pic,
		ItemURL:      normalizeItemURL(card.Data.Item.Main.TargetURL, itemID),
		Condition:    condition,
	}, true
}

func normalizeItemURL(target, itemID string) string {
	if strings.HasPrefix(target, "fleamarket://") {
		return "https://www.goofish.com/item?id=" + itemID
	}
	if strings.HasPrefix(target, "http") {
		return target
	}
	return "https://www.goofish.com/item?id=" + itemID
}

func parsePrice(vals ...any) float64 {
	for _, v := range vals {
		if f := parsePriceOne(v); f > 0 {
			return f
		}
	}
	return 0
}

func parsePriceOne(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case json.Number:
		f, _ := t.Float64()
		return f
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case string:
		s := strings.ReplaceAll(t, "¥", "")
		s = strings.ReplaceAll(s, "￥", "")
		s = strings.ReplaceAll(s, ",", "")
		s = strings.TrimSpace(s)
		if s == "" {
			return 0
		}
		f, _ := strconv.ParseFloat(s, 64)
		return f
	case []any:
		var b strings.Builder
		for _, n := range t {
			if m, ok := n.(map[string]any); ok {
				b.WriteString(fmt.Sprint(m["text"]))
			}
		}
		return parsePriceOne(b.String())
	case map[string]any:
		return parsePrice(t["text"], t["price"], t["soldPrice"], t["value"])
	default:
		return 0
	}
}

func firstString(vals ...any) string {
	for _, v := range vals {
		switch t := v.(type) {
		case nil:
			continue
		case string:
			if s := strings.TrimSpace(t); s != "" && !strings.HasPrefix(s, "map[") {
				return s
			}
		case float64:
			// Avoid scientific notation for seller/user ids.
			if t == float64(int64(t)) && t < 1e18 {
				return strconv.FormatInt(int64(t), 10)
			}
			return strconv.FormatFloat(t, 'f', -1, 64)
		case json.Number:
			return t.String()
		case int:
			return strconv.Itoa(t)
		case int64:
			return strconv.FormatInt(t, 10)
		case map[string]any:
			if s := firstString(t["valueText"], t["text"], t["name"], t["nick"], t["title"], t["url"], t["picUrl"]); s != "" {
				return s
			}
		}
	}
	return ""
}

func toInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case string:
		s := strings.TrimSpace(t)
		s = strings.TrimSuffix(s, "+")
		s = strings.ReplaceAll(s, ",", "")
		s = strings.ReplaceAll(s, "人", "")
		lower := strings.ToLower(s)
		if strings.HasSuffix(lower, "w") {
			f, err := strconv.ParseFloat(strings.TrimSuffix(lower, "w"), 64)
			if err == nil {
				return int(f * 10000)
			}
		}
		if strings.HasSuffix(s, "万") {
			f, err := strconv.ParseFloat(strings.TrimSuffix(s, "万"), 64)
			if err == nil {
				return int(f * 10000)
			}
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int(f)
		}
		n, _ := strconv.Atoi(s)
		return n
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	default:
		return 0
	}
}

func firstInt(vals ...any) int {
	for _, v := range vals {
		if n := toInt(v); n > 0 {
			return n
		}
	}
	return 0
}

func fishTagInt(ex map[string]any, needle string) any {
	for _, key := range []string{"fishTags", "tip", "labelList", "stuffStatusTag", "r2Tags"} {
		raw, ok := ex[key]
		if !ok || raw == nil {
			continue
		}
		if n := scanWantishText(fmt.Sprint(raw), needle); n > 0 {
			return n
		}
		switch t := raw.(type) {
		case []any:
			for _, el := range t {
				if n := scanWantishText(fmt.Sprint(el), needle); n > 0 {
					return n
				}
				if m, ok := el.(map[string]any); ok {
					for _, v := range m {
						if n := scanWantishText(fmt.Sprint(v), needle); n > 0 {
							return n
						}
					}
				}
			}
		case map[string]any:
			for _, v := range t {
				if n := scanWantishText(fmt.Sprint(v), needle); n > 0 {
					return n
				}
			}
		}
	}
	return 0
}

func scanWantishText(s, needle string) int {
	if s == "" || !strings.Contains(s, needle) {
		return 0
	}
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			break
		}
	}
	if b.Len() == 0 {
		return 0
	}
	n, _ := strconv.Atoi(b.String())
	return n
}

// UnwrapJSONString unwraps a JSON-encoded string that itself contains JSON.
func UnwrapJSONString(raw []byte) []byte {
	raw = []byte(strings.TrimSpace(string(raw)))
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

