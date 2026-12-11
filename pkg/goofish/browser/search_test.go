package browser

import (
	"testing"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

func TestBuildSearchPayloadPersonalDefault(t *testing.T) {
	p := buildSearchPayload(goofish.Query{Keyword: "键盘"}, 1)
	prop, _ := p["propValueStr"].(map[string]any)
	filter, _ := prop["searchFilter"].(string)
	if filter != "quickFilter:filterPersonal;" {
		t.Fatalf("personal filter: got %q", filter)
	}
	if p["fromFilter"] != true {
		t.Fatalf("fromFilter want true")
	}
}

func TestBuildSearchPayloadIncludeShops(t *testing.T) {
	p := buildSearchPayload(goofish.Query{Keyword: "键盘", IncludeShops: true}, 1)
	prop, _ := p["propValueStr"].(map[string]any)
	filter, _ := prop["searchFilter"].(string)
	if filter != "" {
		t.Fatalf("shops: want empty filter, got %q", filter)
	}
	if p["fromFilter"] != false {
		t.Fatalf("fromFilter want false")
	}
}

func TestBuildSearchPayloadPriceAndPersonal(t *testing.T) {
	lo, hi := 100.0, 500.0
	p := buildSearchPayload(goofish.Query{Keyword: "键盘", MinPrice: &lo, MaxPrice: &hi}, 2)
	prop, _ := p["propValueStr"].(map[string]any)
	filter, _ := prop["searchFilter"].(string)
	want := "priceRange:100,500;quickFilter:filterPersonal;"
	if filter != want {
		t.Fatalf("got %q want %q", filter, want)
	}
	if p["pageNumber"] != 2 {
		t.Fatalf("pageNumber=%v", p["pageNumber"])
	}
}

func TestMatchQuery(t *testing.T) {
	it := goofish.Item{Location: "上海·浦东", Condition: "几乎全新"}
	if !matchQuery(it, goofish.Query{Region: "上海"}) {
		t.Fatal("region should match")
	}
	if matchQuery(it, goofish.Query{Region: "北京"}) {
		t.Fatal("region should miss")
	}
	if !matchQuery(it, goofish.Query{Condition: "全新"}) {
		t.Fatal("condition should match")
	}
	// unknown condition kept when filter set
	blank := goofish.Item{Location: "上海"}
	if !matchQuery(blank, goofish.Query{Condition: "全新"}) {
		t.Fatal("empty condition should pass until enrich")
	}
}
