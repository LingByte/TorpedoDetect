// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"context"

	"gorm.io/gorm"
)

const defaultBandStep = 100.0

// Service provides market reports / AI briefs (scan orchestration moved to crawler/watch).
type Service struct {
	db *gorm.DB
}

// NewService creates a report-only radar service.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// ReportForKeyword builds a market report from stored listings.
func (s *Service) ReportForKeyword(ctx context.Context, keyword string, limit int) (MarketReport, error) {
	return s.buildReport(ctx, keyword, limit, 15)
}
