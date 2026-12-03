// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import "gorm.io/gorm"

// AutoMigrate creates/updates crawler service tables.
func AutoMigrate(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	return db.AutoMigrate(&Job{}, &JobLog{}, &Schedule{}, &ScheduleRun{}, &RiskEvent{})
}
