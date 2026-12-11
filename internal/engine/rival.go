// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"

	"github.com/LingByte/TorpedoDetect/internal/models"
)

// EnqueueRivalProbe submits listing.search for a lexicon term (non-blocking).
func (ap *AgentPools) EnqueueRivalProbe(ctx context.Context, term string, pages int) (string, error) {
	if term == "" {
		return "", nil
	}
	if pages <= 0 {
		pages = 1
	}
	return ap.SubmitListingSearch(ctx, ListingSearchPayload{
		Keyword:   term,
		Pages:     pages,
		KindHint:  models.ScanKindRival,
		AutoChain: true,
	})
}

// EnqueueRivalTop submits rival searches for top lexicon terms. Returns job count.
func (ap *AgentPools) EnqueueRivalTop(ctx context.Context, n int) (int, error) {
	if n <= 0 {
		n = 3
	}
	terms, err := (models.LexiconTerm{}).TopTerms(ap.db, n)
	if err != nil {
		return 0, err
	}
	ok := 0
	for _, t := range terms {
		if t.Term == "" || !t.ProbeOK {
			continue
		}
		if _, err := ap.EnqueueRivalProbe(ctx, t.Term, 1); err != nil {
			continue
		}
		ok++
	}
	return ok, nil
}
