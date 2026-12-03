// Copyright (c) 2026 lingbyte. All rights reserved.

package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
)

// WebhookConfig configures outbound activity pushes.
type WebhookConfig struct {
	Enabled    bool
	URL        string
	Timeout    time.Duration
	Events     []string // empty = all merchant activity events
	MaxRetries int      // extra attempts after the first (default 2 → 3 total)
}

// Webhook posts merchant activity payloads to a generic HTTP endpoint.
type Webhook struct {
	cfg    WebhookConfig
	client *http.Client
	allow  map[string]struct{}
}

// NewWebhook returns nil when disabled / URL empty.
func NewWebhook(cfg WebhookConfig) *Webhook {
	if !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		return nil
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 2
	}
	w := &Webhook{
		cfg:    cfg,
		client: &http.Client{Timeout: cfg.Timeout},
		allow:  map[string]struct{}{},
	}
	for _, e := range cfg.Events {
		e = strings.TrimSpace(e)
		if e != "" {
			w.allow[e] = struct{}{}
		}
	}
	return w
}

// Enabled reports whether pushes are active.
func (w *Webhook) Enabled() bool { return w != nil && w.cfg.URL != "" }

func (w *Webhook) allowed(event string) bool {
	if w == nil {
		return false
	}
	if len(w.allow) == 0 {
		return true
	}
	_, ok := w.allow[event]
	return ok
}

// HandleEvent is an eventbus handler for radar.merchant.activity.
func (w *Webhook) HandleEvent(ctx context.Context, e *eventbus.Event) error {
	if !w.Enabled() || e == nil {
		return nil
	}
	payload, _ := e.Payload.(map[string]any)
	if payload == nil {
		return nil
	}
	ev, _ := payload["event"].(string)
	if !w.allowed(ev) {
		return nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	attempts := 1 + w.cfg.MaxRetries
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			backoff := time.Duration(i*i) * 200 * time.Millisecond
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
			}
		}
		lastErr = w.postOnce(ctx, body)
		if lastErr == nil {
			return nil
		}
	}
	if logger.Lg != nil {
		logger.Lg.Warn("notify webhook failed after retries",
			zap.Error(lastErr), zap.String("event", ev), zap.Int("attempts", attempts))
	}
	return nil
}

func (w *Webhook) postOnce(ctx context.Context, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TorpedoDetect-notify/1.0")
	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook status %d", resp.StatusCode)
	}
	return nil
}
