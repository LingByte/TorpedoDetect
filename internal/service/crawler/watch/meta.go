// Copyright (c) 2026 lingbyte. All rights reserved.

package watch

import (
	"strconv"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/radarstore"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// TaskWatch is the composite watch-scan job kind.
const TaskWatch crawl.Task = "watch"

const (
	MetaWatchID = radarstore.MetaKeyWatchID
	MetaRunID   = radarstore.MetaKeyRunID
)

// IsWatchJob reports whether the job is a watch composite scan.
func IsWatchJob(job *workpool.Job) bool {
	if job == nil || job.Meta == nil {
		return false
	}
	if crawl.Task(job.Meta[crawl.MetaTask]) == TaskWatch {
		return true
	}
	return job.Meta[MetaRunID] != "" && job.Meta[MetaWatchID] != ""
}

func setWatchMeta(job *workpool.Job, watchID, runID uint) {
	if job.Meta == nil {
		job.Meta = map[string]string{}
	}
	job.Meta[crawl.MetaTask] = string(TaskWatch)
	job.Meta[MetaWatchID] = strconv.FormatUint(uint64(watchID), 10)
	job.Meta[MetaRunID] = strconv.FormatUint(uint64(runID), 10)
}
