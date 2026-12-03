// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

// Task identifies the concrete crawl unit carried in job.Meta["task"].
type Task string

const (
	// TaskSearch lists cards for a keyword (Target / Meta keyword).
	TaskSearch Task = "search"
	// TaskDetail fetches one listing detail (Meta item_id or Target).
	TaskDetail Task = "detail"
	// TaskEnrich fills details for a batch (Meta items_json or prior search payload).
	TaskEnrich Task = "enrich"
)

const (
	MetaTask     = "task"
	MetaKeyword  = "keyword"
	MetaItemID   = "item_id"
	MetaPages    = "pages"
	MetaItemsJSON = "items_json"
)
