// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package common

import "sync"

// SignalHandler handles a process-wide synchronous domain event.
type SignalHandler func(sender any, params ...any)

// Signals is a simple in-process pub/sub bus for domain side-effects.
type Signals struct {
	mu       sync.RWMutex
	handlers map[string][]SignalHandler
}

var defaultSignals = &Signals{handlers: make(map[string][]SignalHandler)}

// Sig returns the process-wide signal bus.
func Sig() *Signals { return defaultSignals }

// Connect registers a handler for an event name.
func (s *Signals) Connect(event string, handler SignalHandler) {
	if handler == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[event] = append(s.handlers[event], handler)
}

// Emit invokes all handlers for an event synchronously.
func (s *Signals) Emit(event string, sender any, params ...any) {
	s.mu.RLock()
	hs := append([]SignalHandler(nil), s.handlers[event]...)
	s.mu.RUnlock()
	for _, h := range hs {
		h(sender, params...)
	}
}
