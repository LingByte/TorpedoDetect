package parse

import (
	"strings"
	"testing"
)

func TestParseConditionFromMap(t *testing.T) {
	m := map[string]any{
		"propertyText": "成色",
		"valueText":    "几乎全新",
		"text":         "几乎全新",
	}
	got := parseCondition(m, "fallback")
	if got != "几乎全新" {
		t.Fatalf("got %q", got)
	}
}

func TestParseSellerHead(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{
    "baseInfo":{"kcUserId":"2218307652680","self":false},
    "module":{
      "base":{
        "displayName":"大狗我叫叫叫",
        "ipLocation":"菏泽",
        "introduction":"只卖键盘",
        "avatar":{"avatar":"https://img.example/a.jpg"},
        "ylzTags":[{"text":"鱼力值较好"}]
      },
      "social":{"followers":12,"following":3},
      "tabs":{"item":{"number":8}},
      "shop":{}
    }
  }
}`)
	// 加密 clickParam seller_id → 应解析成数字 kcUserId
	s, err := ParseSellerHead(raw, "XSR6zZ/aEw+xKMJe0d2zVA==")
	if err != nil {
		t.Fatal(err)
	}
	if s.SellerID != "2218307652680" {
		t.Fatalf("want numeric kcUserId, got %q", s.SellerID)
	}
	if s.Nick != "大狗我叫叫叫" || s.Location != "菏泽" || s.Fans != 12 || s.ItemCount != 8 {
		t.Fatalf("%+v", s)
	}
	if !strings.Contains(s.CreditText, "鱼力值") {
		t.Fatalf("credit %q", s.CreditText)
	}
	if s.ProfileURL == "" {
		t.Fatal("profile url")
	}
}

func TestParseSellerItemList(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{
    "totalCount":2,
    "nextPage":false,
    "itemGroupList":[
      {"groupId":1,"groupName":"综合","itemNumber":2,"defaultGroup":true},
      {"groupId":2,"groupName":"在售","itemNumber":2,"defaultGroup":true}
    ],
    "cardList":[{
      "cardType":1003,
      "cardData":{
        "id":"1107126093131",
        "title":"初号机主题机械键盘",
        "priceInfo":{"price":"162"},
        "picInfo":{"picUrl":"http://img.example/1.jpg"},
        "detailParams":{"itemId":"1107126093131","soldPrice":"162"}
      }
    }]
  }
}`)
	page, err := ParseSellerItemList(raw, "2218307652680")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ItemID != "1107126093131" {
		t.Fatalf("%+v", page.Items)
	}
	if page.Items[0].Price != 162 || page.Items[0].SellerID != "2218307652680" {
		t.Fatalf("%+v", page.Items[0])
	}
	g, ok := PickOnSaleGroup(page.Groups)
	if !ok || g.GroupName != "在售" {
		t.Fatalf("group %+v", g)
	}
}
