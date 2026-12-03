// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

func TestTaskMetaHelpers(t *testing.T) {
	j := &workpool.Job{Target: "kw"}
	if TaskOf(j) != TaskSearch || Keyword(j) != "kw" {
		t.Fatal(TaskOf(j), Keyword(j))
	}
	SetTask(j, TaskDetail)
	j.Meta[MetaItemID] = "i1"
	if TaskOf(j) != TaskDetail || ItemID(j) != "i1" {
		t.Fatal(j.Meta)
	}
	j.Meta[MetaPages] = "3"
	if Pages(j) != 3 {
		t.Fatal(Pages(j))
	}
}
