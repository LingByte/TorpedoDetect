// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

// Command relay-demo 演示 pkg/relay：OpenAI 兼容 Chat（含可选流式）。
//
//	set OPENAI_API_KEY=sk-...
//	go run ./cmd/relay-demo -model=gpt-4o-mini -prompt="用一句话打招呼"
//
//	# 自定义 BaseURL（如 Minimax / 本地网关）
//	go run ./cmd/relay-demo -base-url=https://api.example.com/v1 -key=sk-xxx -model=...
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/relay"
	"github.com/LingByte/TorpedoDetect/pkg/relay/channel/openai"
	"github.com/LingByte/TorpedoDetect/pkg/relay/meter"
)

func main() {
	var (
		apiKey  = flag.String("key", "", "API key (default: env OPENAI_API_KEY)")
		baseURL = flag.String("base-url", "", "OpenAI-compatible base URL")
		model   = flag.String("model", "gpt-4o-mini", "model name")
		prompt  = flag.String("prompt", "Say hello in one short sentence.", "user prompt")
		stream  = flag.Bool("stream", false, "use ChatStream")
		timeout = flag.Duration("timeout", 60*time.Second, "request timeout")
	)
	flag.Parse()

	key := strings.TrimSpace(*apiKey)
	if key == "" {
		key = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	}
	if key == "" {
		fatal(fmt.Errorf("missing API key: set -key or OPENAI_API_KEY"))
	}

	opts := []openai.Option{}
	if u := strings.TrimSpace(*baseURL); u != "" {
		opts = append(opts, openai.WithBaseURL(u))
	}

	client := relay.New(
		relay.WithProvider(openai.NewProvider(key, opts...)),
		relay.WithMeter(meter.NewMemoryMeter()),
		relay.WithTimeout(*timeout),
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	req := &relay.ChatRequest{
		Model: *model,
		Messages: []relay.Message{
			{Role: "user", Content: *prompt},
		},
	}

	if *stream {
		if err := runStream(ctx, client, req); err != nil {
			fatal(err)
		}
	} else {
		if err := runChat(ctx, client, req); err != nil {
			fatal(err)
		}
	}
}

func runChat(ctx context.Context, client *relay.Client, req *relay.ChatRequest) error {
	resp, err := client.Chat(ctx, req)
	if err != nil {
		return err
	}
	if len(resp.Choices) > 0 {
		fmt.Printf("response: %v\n", resp.Choices[0].Message.Content)
	}
	fmt.Printf("usage: input=%d output=%d total=%d provider=%s\n",
		resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.Usage.TotalTokens, resp.Provider)

	raw, _ := json.MarshalIndent(resp, "", "  ")
	fmt.Printf("\n%s\n", raw)
	return nil
}

func runStream(ctx context.Context, client *relay.Client, req *relay.ChatRequest) error {
	req.Stream = true
	result, err := client.ChatStream(ctx, req)
	if err != nil {
		return err
	}
	fmt.Print("response: ")
	for chunk := range result.Ch {
		if chunk.Err != nil {
			return chunk.Err
		}
		if chunk.Delta != "" {
			fmt.Print(chunk.Delta)
		}
	}
	fmt.Println()
	fmt.Printf("usage: input=%d output=%d total=%d\n",
		result.Usage.InputTokens, result.Usage.OutputTokens, result.Usage.TotalTokens)
	return nil
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "relay-demo: %v\n", err)
	os.Exit(1)
}
