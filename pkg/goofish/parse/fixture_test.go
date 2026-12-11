package parse

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	p := filepath.Join("testdata", name)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return raw
}

func TestFixtureDetailNested(t *testing.T) {
	d, err := ParseItemDetail(readFixture(t, "detail_nested.json"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "嵌套详情机" || d.WantCount != 8 || d.Description != "正文在嵌套里" {
		t.Fatalf("%+v", d)
	}
	if d.Condition != "几乎全新" {
		t.Fatalf("condition=%q", d.Condition)
	}
	if d.SellerNick != "测试卖家" || d.SellerID != "2218307652680" || d.Location != "杭州" {
		t.Fatalf("seller %+v", d)
	}
	if len(d.ImageURLs) < 2 || d.ImageURL == "" {
		t.Fatalf("images %+v", d.ImageURLs)
	}
}

func TestFixtureDetailStringifiedData(t *testing.T) {
	d, err := ParseItemDetail(readFixture(t, "detail_stringified_data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "字符串data" || d.WantCount != 3 || d.Price != 128.5 {
		t.Fatalf("%+v", d)
	}
	if d.Condition != "几乎全新" {
		t.Fatalf("condition=%q", d.Condition)
	}
	if d.SellerNick != "卖家A" || d.SellerID != "99" {
		t.Fatalf("seller %+v", d)
	}
}

func TestFixtureDetailRiskCaptcha(t *testing.T) {
	raw := readFixture(t, "detail_risk_captcha.json")
	_, err := ParseItemDetail(raw)
	if !errors.Is(err, goofish.ErrNeedCaptcha) {
		t.Fatalf("err=%v", err)
	}
	url := ExtractVerifyURL(raw)
	if url == "" || !strings.Contains(url, "punish") {
		t.Fatalf("verifyURL=%q", url)
	}
}

func TestFixtureSellerHead(t *testing.T) {
	s, err := ParseSellerHead(readFixture(t, "seller_head.json"), "2218307652680")
	if err != nil {
		t.Fatal(err)
	}
	if s.Nick != "大狗我叫叫叫" || s.Location != "菏泽" || s.Fans != 12 || s.ItemCount != 8 {
		t.Fatalf("%+v", s)
	}
	if s.Avatar == "" || s.CreditText == "" {
		t.Fatalf("avatar/credit %+v", s)
	}
}

func TestFixtureSellerItems(t *testing.T) {
	page, err := ParseSellerItemList(readFixture(t, "seller_items.json"), "2218307652680")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || !page.HasNext || page.TotalCount != 2 {
		t.Fatalf("%+v", page)
	}
	if page.Items[0].Price != 162 || page.Items[0].SellerID != "2218307652680" {
		t.Fatalf("%+v", page.Items[0])
	}
	g, ok := PickOnSaleGroup(page.Groups)
	if !ok || g.GroupName != "在售" {
		t.Fatalf("group %+v ok=%v", g, ok)
	}
}

func TestFixtureSearchRisk(t *testing.T) {
	raw := readFixture(t, "search_risk_rgv.json")
	_, _, _, err := ParseSearchResponse(raw)
	if !goofish.IsRiskErr(err) {
		t.Fatalf("err=%v", err)
	}
	if ExtractVerifyURL(raw) == "" {
		t.Fatal("expected verify url")
	}
}

