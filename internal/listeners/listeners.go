// Copyright (c) 2026 lingbyte. All rights reserved.

package listeners

import (
	"context"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/internal/notify"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
)

// Register wires domain side-effect handlers onto the application event bus.
func Register(bus eventbus.Bus, hook *notify.Webhook) {
	if bus == nil {
		return
	}
	bus.Subscribe(constants.EventRadarScanStarted, onRadarScanStarted)
	bus.Subscribe(constants.EventRadarScanListReady, onRadarScanListReady)
	bus.Subscribe(constants.EventRadarScanEnriching, onRadarScanEnriching)
	bus.Subscribe(constants.EventRadarScanFinished, onRadarScanFinished)
	bus.Subscribe(constants.EventRadarScanFailed, onRadarScanFailed)
	bus.Subscribe(constants.EventRadarMerchantActivity, onRadarMerchantActivity)
	if hook != nil && hook.Enabled() {
		bus.Subscribe(constants.EventRadarMerchantActivity, hook.HandleEvent)
		logger.Lg.Info("notify webhook subscribed for merchant activity")
	}
	logger.Lg.Info("eventbus listeners registered")
}

func onRadarScanStarted(_ context.Context, e *eventbus.Event) error {
	p, _ := e.Payload.(map[string]any)
	logger.Lg.Info("radar scan started",
		zap.Any("runId", p["runId"]),
		zap.Any("watchId", p["watchId"]),
		zap.Any("keyword", p["keyword"]),
	)
	return nil
}

func onRadarScanListReady(_ context.Context, e *eventbus.Event) error {
	p, _ := e.Payload.(map[string]any)
	logger.Lg.Info("radar scan list ready",
		zap.Any("runId", p["runId"]),
		zap.Any("watchId", p["watchId"]),
		zap.Any("fetched", p["fetched"]),
	)
	return nil
}

func onRadarScanEnriching(_ context.Context, e *eventbus.Event) error {
	p, _ := e.Payload.(map[string]any)
	logger.Lg.Info("radar scan enriching details",
		zap.Any("runId", p["runId"]),
		zap.Any("watchId", p["watchId"]),
		zap.Any("count", p["count"]),
	)
	return nil
}

func onRadarScanFinished(_ context.Context, e *eventbus.Event) error {
	p, _ := e.Payload.(map[string]any)
	logger.Lg.Info("radar scan finished",
		zap.Any("runId", p["runId"]),
		zap.Any("watchId", p["watchId"]),
		zap.Any("created", p["created"]),
		zap.Any("updated", p["updated"]),
	)
	return nil
}

func onRadarScanFailed(_ context.Context, e *eventbus.Event) error {
	p, _ := e.Payload.(map[string]any)
	fields := []zap.Field{zap.Any("runId", p["runId"]), zap.Any("error", p["error"])}
	if cause, ok := p["cause"]; ok && cause != nil && cause != p["error"] {
		fields = append(fields, zap.Any("cause", cause))
	}
	logger.Lg.Warn("radar scan failed", fields...)
	return nil
}

func onRadarMerchantActivity(_ context.Context, e *eventbus.Event) error {
	p, _ := e.Payload.(map[string]any)
	logger.Lg.Info("merchant activity",
		zap.Any("event", p["event"]),
		zap.Any("sellerId", p["sellerId"]),
		zap.Any("itemId", p["itemId"]),
		zap.Any("nick", p["nick"]),
		zap.Any("title", p["title"]),
		zap.Any("price", p["price"]),
	)
	return nil
}
