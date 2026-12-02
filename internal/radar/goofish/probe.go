// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"fmt"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// ProbeEval navigates home (mtop available) then runs JS, returning the evaluate result bytes.
// Used by cmd/probe-detail for live debugging.
func ProbeEval(s *Session, js string, timeout time.Duration) ([]byte, error) {
	if s == nil {
		return nil, ErrBrowser
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureBrowser(s.cfg.Headless); err != nil {
		return nil, err
	}
	s.throttle()
	if err := s.runTab(30*time.Second,
		chromedp.Navigate(homeURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	); err != nil {
		return nil, fmt.Errorf("%w: probe navigate: %v", ErrBrowser, err)
	}
	var result any
	if err := s.runTab(timeout, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return nil, err
	}
	return normalizeEvaluateResult(result)
}
