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
	items, ret, err := ParseSearchResponse(raw)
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
	_, _, err := ParseSearchResponse([]byte(`{"ret":["RGV587_ERROR::SM"],"data":{}}`))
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
