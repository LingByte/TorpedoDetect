// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"context"

	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
)

func (h *Handlers) publish(ctx context.Context, name string, payload map[string]any) {
	if h == nil || h.events == nil {
		return
	}
	_ = h.events.Publish(ctx, eventbus.New(name, payload))
}
