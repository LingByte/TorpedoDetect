// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import "testing"

func TestTaskConstants(t *testing.T) {
	if TaskSearch != "search" || TaskDetail != "detail" || TaskEnrich != "enrich" {
		t.Fatal(TaskSearch, TaskDetail, TaskEnrich)
	}
	if MetaTask == "" || MetaKeyword == "" || MetaItemID == "" || MetaPages == "" || MetaItemsJSON == "" {
		t.Fatal("meta keys")
	}
}
