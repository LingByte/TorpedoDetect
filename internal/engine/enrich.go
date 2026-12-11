// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
)

// EnqueueEnrichPending submits listing.enrich for pending detail rows (non-blocking).
func (ap *AgentPools) EnqueueEnrichPending(ctx context.Context, limit int) (string, error) {
	if limit <= 0 {
		limit = 15
	}
	return ap.SubmitEnrich(ctx, EnrichPayload{Limit: limit})
}
