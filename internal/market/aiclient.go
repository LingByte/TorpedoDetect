// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package market

import (
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/pkg/relay"
	"github.com/LingByte/TorpedoDetect/pkg/relay/channel/claude"
	"github.com/LingByte/TorpedoDetect/pkg/relay/channel/openai"
)

// NewRelayClient builds a pkg/relay client from AIConfig (openai | anthropic).
// Returns nil when AI is disabled or apiKey is empty.
func NewRelayClient(aiCfg configs.AIConfig) *relay.Client {
	if !aiCfg.Enabled || strings.TrimSpace(aiCfg.APIKey) == "" {
		return nil
	}
	provider := strings.ToLower(strings.TrimSpace(aiCfg.Provider))
	base := strings.TrimSpace(aiCfg.BaseURL)
	key := strings.TrimSpace(aiCfg.APIKey)

	var opts []relay.Option
	switch provider {
	case "anthropic", "claude", "minimax":
		cOpts := []claude.Option{}
		if base != "" {
			cOpts = append(cOpts, claude.WithBaseURL(base))
		}
		opts = append(opts, relay.WithProvider(claude.NewProvider(key, cOpts...)))
	default: // openai
		oOpts := []openai.Option{}
		if base != "" {
			oOpts = append(oOpts, openai.WithBaseURL(base))
		}
		opts = append(opts, relay.WithProvider(openai.NewProvider(key, oOpts...)))
	}
	if d, err := time.ParseDuration(aiCfg.Timeout); err == nil && d > 0 {
		opts = append(opts, relay.WithTimeout(d))
	}
	return relay.New(opts...)
}

// ResolveAIModel returns configured model or a sensible default per provider.
func ResolveAIModel(aiCfg configs.AIConfig) string {
	if m := strings.TrimSpace(aiCfg.Model); m != "" {
		return m
	}
	switch strings.ToLower(strings.TrimSpace(aiCfg.Provider)) {
	case "anthropic", "claude", "minimax":
		return "MiniMax-M2.5"
	default:
		return "gpt-4o-mini"
	}
}
