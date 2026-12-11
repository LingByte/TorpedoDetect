package parse

import (
	"errors"
	"testing"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

func TestClassifyRet(t *testing.T) {
	cases := []struct {
		ret string
		want error
	}{
		{"SUCCESS::调用成功", nil},
		{"TIMEOUT::接口超时", goofish.ErrTimeout},
		{"FAIL_SYS_USER_VALIDATE", goofish.ErrNeedCaptcha},
		{"RGV587_ERROR::SM", goofish.ErrRiskControl},
		{"TRAFFIC_LIMIT", goofish.ErrRateLimited},
		{"TOKEN_EXPIRED", goofish.ErrSessionExpired},
		{"FAIL::mtop_unavailable", goofish.ErrBizFail},
	}
	for _, tc := range cases {
		err := classifyRet(tc.ret)
		if tc.want == nil {
			if err != nil {
				t.Fatalf("ret=%q got %v", tc.ret, err)
			}
			continue
		}
		if !errors.Is(err, tc.want) {
			t.Fatalf("ret=%q got %v want %v", tc.ret, err, tc.want)
		}
	}
}

func TestParseSearchResponseSuccess(t *testing.T) {
	raw := []byte(`{
  "ret": ["SUCCESS::调用成功"],
  "data": {
    "resultList": [
      {
        "data": {
          "item": {
            "main": {
              "exContent": {
                "itemId": "123",
                "title": "测试商品",
                "price": [{"text":"99"}],
                "userNickName": "卖家A",
                "picUrl": "//img.example/a.jpg"
              },
              "clickParam": {"args": {"seller_id": "u1"}},
              "targetUrl": "fleamarket://item?id=123"
            }
          }
        }
      }
    ]
  }
}`)
	items, ret, skipped, err := ParseSearchResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ret == "" || skipped != 0 || len(items) != 1 {
		t.Fatalf("ret=%q skipped=%d n=%d", ret, skipped, len(items))
	}
	it := items[0]
	if it.ItemID != "123" || it.Title != "测试商品" || it.Price != 99 || it.SellerID != "u1" {
		t.Fatalf("%+v", it)
	}
	if it.ImageURL != "https://img.example/a.jpg" {
		t.Fatalf("image=%s", it.ImageURL)
	}
	if it.ItemURL != "https://www.goofish.com/item?id=123" {
		t.Fatalf("url=%s", it.ItemURL)
	}
}

func TestParseSearchResponseRisk(t *testing.T) {
	raw := []byte(`{"ret":["RGV587_ERROR::SM"],"data":{}}`)
	_, _, _, err := ParseSearchResponse(raw)
	if !errors.Is(err, goofish.ErrRiskControl) {
		t.Fatalf("got %v", err)
	}
}

func TestIsRiskErr(t *testing.T) {
	if !goofish.IsRiskErr(goofish.ErrNeedCaptcha) || !goofish.IsRiskErr(goofish.ErrRateLimited) {
		t.Fatal()
	}
	if goofish.IsRiskErr(goofish.ErrTimeout) {
		t.Fatal()
	}
}

