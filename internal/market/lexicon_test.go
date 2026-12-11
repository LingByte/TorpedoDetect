// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package market

import (
	"strings"
	"testing"
)

func TestExtractTerms_KeepsSlangishFragments(t *testing.T) {
	terms := ExtractTerms("出哈基米账号 便宜包邮")
	joined := strings.Join(terms, ",")
	if !strings.Contains(joined, "哈基米") && !strings.Contains(joined, "哈基") {
		t.Fatalf("expected 哈基米-like term in %v", terms)
	}
	for _, term := range terms {
		if term == "包邮" || term == "便宜" {
			t.Fatalf("stop word leaked: %s", term)
		}
	}
}

func TestExtractTerms_KeepsEnglishWholeWord(t *testing.T) {
	terms := ExtractTerms("Seedance Pro 账号 会员还没到期")
	joined := strings.Join(terms, "|")
	if !strings.Contains(joined, "Seedance") {
		t.Fatalf("want whole Seedance, got %v", terms)
	}
	for _, bad := range []string{"ee", "ed", "da", "nc", "Se", "See", "eed"} {
		for _, term := range terms {
			if term == bad {
				t.Fatalf("latin crumb leaked: %q in %v", bad, terms)
			}
		}
	}
	if strings.Contains(joined, "不退不换") {
		t.Fatalf("stop phrase should be filtered when present alone")
	}
}

func TestExtractTerms_DropsPureDigits(t *testing.T) {
	terms := ExtractTerms("会员 30 天 80积分")
	for _, term := range terms {
		if term == "30" || term == "80" {
			t.Fatalf("digit noise: %v", terms)
		}
	}
}

func TestParseLexiconAIContent_Wrapped(t *testing.T) {
	terms, err := ParseLexiconAIContent(`{"terms":["哈基米","Seedance","包邮","30"]}`)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(terms, ",")
	if !strings.Contains(joined, "哈基米") || !strings.Contains(joined, "Seedance") {
		t.Fatalf("want slang+brand, got %v", terms)
	}
	for _, term := range terms {
		if term == "包邮" || term == "30" {
			t.Fatalf("noise leaked: %v", terms)
		}
	}
}

func TestParseLexiconAIContent_ArrayFence(t *testing.T) {
	terms, err := ParseLexiconAIContent("```json\n[\"机械键盘\",\"HHKB\"]\n```")
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 2 {
		t.Fatalf("got %v", terms)
	}
}

func TestParseLexiconAIContent_LooseLines(t *testing.T) {
	terms, err := ParseLexiconAIContent("1. 哈基米账号｜Seedance Pro｜包邮\n2. HHKB｜机械键盘")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(terms, ",")
	if !strings.Contains(joined, "哈基米账号") || !strings.Contains(joined, "HHKB") {
		t.Fatalf("got %v", terms)
	}
	for _, term := range terms {
		if term == "包邮" {
			t.Fatalf("stop leaked: %v", terms)
		}
	}
}
