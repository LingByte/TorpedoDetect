package goofish

import "testing"

func TestParseSearchResponse(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{
    "resultList":[{
      "data":{"item":{"main":{
        "exContent":{
          "itemId":"123",
          "title":"测试键盘",
          "price":[{"text":"¥"},{"text":"299"}],
          "area":"上海",
          "userNickName":"nick",
          "picUrl":"//img.example.com/a.jpg"
        },
        "clickParam":{"args":{"seller_id":"9","wantNum":"12","publishTime":"1700000000000","cCatId":"c1"}},
        "targetUrl":"fleamarket://item?id=123"
      }}}
    }]
  }
}`)
	items, ret, _, err := ParseSearchResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(ret, "SUCCESS") {
		t.Fatalf("ret=%s", ret)
	}
	if len(items) != 1 {
		t.Fatalf("len=%d", len(items))
	}
	it := items[0]
	if it.ItemID != "123" || it.Price != 299 || it.WantCount != 12 {
		t.Fatalf("%+v", it)
	}
	if it.ImageURL != "https://img.example.com/a.jpg" {
		t.Fatalf("image=%s", it.ImageURL)
	}
}

func TestClassifyRisk(t *testing.T) {
	_, _, _, err := ParseSearchResponse([]byte(`{"ret":["RGV587_ERROR::SM"],"data":{}}`))
	if err != ErrRiskControl {
		t.Fatalf("err=%v", err)
	}
}

func TestParseDetailEngagement(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{"itemDO":{"wantCnt":88,"browseCnt":1200,"collectCnt":5}}
}`)
	want, browse, collect, err := parseDetailEngagement(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want != 88 || browse != 1200 || collect != 5 {
		t.Fatalf("want=%d browse=%d collect=%d", want, browse, collect)
	}
}

func TestParseDetailEngagementStringCounts(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{"itemDO":{"wantCnt":"126","browseCnt":"3.2万","collectCnt":"9"}}
}`)
	want, browse, collect, err := parseDetailEngagement(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want != 126 || browse != 32000 || collect != 9 {
		t.Fatalf("want=%d browse=%d collect=%d", want, browse, collect)
	}
}

func TestParseItemDetailBody(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{
    "itemDO":{
      "title":"测试机",
      "desc":"九成新<br/>包邮",
      "soldPrice":"128.5",
      "originalPrice":"299",
      "wantCnt":3,
      "browseCnt":40,
      "collectCnt":1,
      "stuffStatus":"几乎全新",
      "imageInfos":[{"url":"//img.example.com/a.jpg"},{"url":"https://img.example.com/b.jpg"}]
    },
    "sellerDO":{"nick":"卖家A","city":"杭州","sellerId":"99"}
  }
}`)
	d, err := parseItemDetail(raw)
	if err != nil {
		t.Fatal(err)
	}
	if d.WantCount != 3 || d.Price != 128.5 || d.OriginalPrice != 299 {
		t.Fatalf("%+v", d)
	}
	if d.Description != "九成新\n包邮" {
		t.Fatalf("desc=%q", d.Description)
	}
	if d.SellerNick != "卖家A" || d.Location != "杭州" {
		t.Fatalf("seller %+v", d)
	}
	if len(d.ImageURLs) < 2 || d.ImageURL == "" {
		t.Fatalf("images %+v", d.ImageURLs)
	}
}

func TestParseItemDetailNestedDesc(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{
    "open":{
      "item":{
        "itemDO":{
          "title":"嵌套",
          "wantCnt":8,
          "richTextDesc":"<p>正文在嵌套里</p>"
        }
      }
    }
  }
}`)
	d, err := parseItemDetail(raw)
	if err != nil {
		t.Fatal(err)
	}
	if d.WantCount != 8 {
		t.Fatalf("want=%d", d.WantCount)
	}
	if d.Description != "正文在嵌套里" {
		t.Fatalf("desc=%q", d.Description)
	}
}

func TestParsePriceDecimal(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{"resultList":[{
    "data":{"item":{"main":{
      "exContent":{
        "itemId":"9",
        "title":"小数价",
        "price":[{"text":"¥"},{"text":"48"},{"text":"."},{"text":"9"}]
      },
      "clickParam":{"args":{}},
      "targetUrl":"fleamarket://item?id=9"
    }}}
  }]}
}`)
	items, _, _, err := ParseSearchResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Price != 48.9 {
		t.Fatalf("%+v", items)
	}
}

func TestParseSkipsZeroPrice(t *testing.T) {
	raw := []byte(`{
  "ret":["SUCCESS::调用成功"],
  "data":{"resultList":[{
    "data":{"item":{"main":{
      "exContent":{"itemId":"1","title":"零价","price":[{"text":"¥"},{"text":"0"}]},
      "clickParam":{"args":{}},
      "targetUrl":"fleamarket://item?id=1"
    }}}
  }]}
}`)
	items, _, _, err := ParseSearchResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("expected skip zero price, got %+v", items)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (len(s) > 0 && (stringIndex(s, sub) >= 0)))
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
