// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
)

// CollectorOptions configures the Goofish collector backend.
type CollectorOptions struct {
	ProfileDir     string
	Headless       bool
	CallInterval   time.Duration
	DetailInterval time.Duration
}

// BuildCollector creates the production Goofish collector and session.
func BuildCollector(opts CollectorOptions) (collect.Collector, *goofish.Session, error) {
	if opts.ProfileDir == "" {
		opts.ProfileDir = "data/goofish-profile"
	}
	if opts.CallInterval <= 0 {
		opts.CallInterval = 800 * time.Millisecond
	}
	if opts.DetailInterval <= 0 {
		opts.DetailInterval = 2500 * time.Millisecond
	}
	sess, err := goofish.NewSession(goofish.SessionConfig{
		ProfileDir:     opts.ProfileDir,
		Headless:       opts.Headless,
		CallInterval:   opts.CallInterval,
		DetailInterval: opts.DetailInterval,
	})
	if err != nil {
		return nil, nil, err
	}
	return goofish.NewCollector(sess), sess, nil
}

// MustBuildCollector is like BuildCollector but returns a wrapped error for startup.
func MustBuildCollector(opts CollectorOptions) (collect.Collector, *goofish.Session, error) {
	c, s, err := BuildCollector(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("goofish collector: %w", err)
	}
	return c, s, nil
}
