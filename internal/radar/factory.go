// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"gorm.io/gorm"
)

// PoolOptions configures the Goofish session pool.
type SessionPoolOptions struct {
	ProfileDir     string // legacy default profile migrated into DB
	Headless       bool
	CallInterval   time.Duration
	DetailInterval time.Duration
	ProfilesRoot   string
}

// BuildSessionPool migrates the default profile if needed and opens the pool.
func BuildSessionPool(db *gorm.DB, opts SessionPoolOptions) (*goofish.Pool, error) {
	if opts.ProfileDir == "" {
		opts.ProfileDir = "data/goofish-profile"
	}
	if opts.CallInterval <= 0 {
		opts.CallInterval = 800 * time.Millisecond
	}
	if opts.DetailInterval <= 0 {
		opts.DetailInterval = 8 * time.Second
	}
	if opts.ProfilesRoot == "" {
		opts.ProfilesRoot = "data/goofish-profiles"
	}
	if _, err := models.EnsureDefaultSession(db, "默认会话", opts.ProfileDir); err != nil {
		return nil, fmt.Errorf("ensure default session: %w", err)
	}
	pool, err := goofish.NewPool(db, goofish.PoolConfig{
		Headless:       opts.Headless,
		CallInterval:   opts.CallInterval,
		DetailInterval: opts.DetailInterval,
		ProfilesRoot:   opts.ProfilesRoot,
	})
	if err != nil {
		return nil, fmt.Errorf("goofish session pool: %w", err)
	}
	return pool, nil
}
