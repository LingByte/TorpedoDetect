// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

func TestParserParseAndMapItem(t *testing.T) {
	items, err := (Parser{}).Parse(context.Background(), nil, nil)
	if err != nil || items != nil {
		t.Fatal(err, items)
	}
	src := []collect.Item{{ItemID: "i", Title: "t", ItemURL: "u", Price: 1.5, SellerNick: "n"}}
	body, _ := json.Marshal(src)
	out, err := (Parser{}).Parse(context.Background(), nil, &crawl.FetchResult{Body: body})
	if err != nil || len(out) != 1 || out[0].ID != "i" || out[0].Title != "t" {
		t.Fatalf("%+v %v", out, err)
	}
	if out[0].Payload["sellerNick"] != "n" {
		t.Fatal(out[0].Payload)
	}
	mapped := MapItem(src[0], time.Unix(1, 0).UTC())
	if mapped.FetchedAt.Unix() != 1 {
		t.Fatal(mapped.FetchedAt)
	}
}

func TestParserBadJSON(t *testing.T) {
	_, err := (Parser{}).Parse(context.Background(), nil, &crawl.FetchResult{Body: []byte("{")})
	if err == nil {
		t.Fatal("want json error")
	}
}
