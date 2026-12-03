// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"strconv"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// TaskOf returns the crawl task kind; empty/unknown defaults to TaskSearch when Target is set.
func TaskOf(job *workpool.Job) Task {
	if job == nil {
		return ""
	}
	if job.Meta != nil {
		if t := Task(job.Meta[MetaTask]); t == TaskSearch || t == TaskDetail || t == TaskEnrich {
			return t
		}
	}
	if job.Target != "" {
		return TaskSearch
	}
	return ""
}

// Keyword returns search keyword from Meta or Target.
func Keyword(job *workpool.Job) string {
	if job == nil {
		return ""
	}
	if job.Meta != nil {
		if k := job.Meta[MetaKeyword]; k != "" {
			return k
		}
	}
	return job.Target
}

// ItemID returns detail item id from Meta or Target.
func ItemID(job *workpool.Job) string {
	if job == nil {
		return ""
	}
	if job.Meta != nil {
		if id := job.Meta[MetaItemID]; id != "" {
			return id
		}
	}
	return job.Target
}

// Pages returns search page count (default 1).
func Pages(job *workpool.Job) int {
	if job == nil || job.Meta == nil {
		return 1
	}
	n, err := strconv.Atoi(job.Meta[MetaPages])
	if err != nil || n < 1 {
		return 1
	}
	if n > 5 {
		return 5
	}
	return n
}

// SetTask ensures Meta map and writes task kind.
func SetTask(job *workpool.Job, task Task) {
	if job == nil {
		return
	}
	if job.Meta == nil {
		job.Meta = map[string]string{}
	}
	job.Meta[MetaTask] = string(task)
}
