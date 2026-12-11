// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

// Package models 存放领域持久化实体（GORM）。
// 认证 Cookie 不入库：Session 只登记 Profile 路径与池调度元数据。
package models

// All 返回当前应 AutoMigrate 的实体。
func All() []any {
	return []any{
		&Session{},
		&Track{},
		&Merchant{},
		&MerchantFollow{},
		&Listing{},
		&ListingSnapshot{},
		&Watch{},
		&ScanRun{},
		&LexiconTerm{},
		&OpportunityBriefRow{},
	}
}
