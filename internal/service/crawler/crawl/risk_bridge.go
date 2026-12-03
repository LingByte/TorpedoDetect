// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
)

// RiskBridge adapts risk.Handler to RiskHandler without importing cycles the other way.
type RiskBridge struct {
	Inner risk.Handler
}

// Handle implements RiskHandler.
func (b RiskBridge) Handle(ctx context.Context, req FetchRequest, raw *FetchResult, err error) error {
	in := risk.Incident{Err: err}
	if req.Session != nil {
		in.SessionID = req.Session.ID
		if req.Session.Meta != nil {
			in.Platform = req.Session.Meta["platform"]
		}
	}
	if req.Job != nil {
		in.JobID = req.Job.ID
	}
	if raw != nil {
		in.Hint = raw.RiskHint
		in.ErrType = raw.ErrType
	}
	return b.Inner.Apply(ctx, in)
}

// NewDefaultRisk builds a RiskHandler over a SessionPool cooler.
func NewDefaultRisk(sessions SessionPool) RiskHandler {
	return RiskBridge{Inner: risk.NewHandler(sessions)}
}

// NewDefaultRiskWithStore builds RiskHandler with DB/memory persistence.
func NewDefaultRiskWithStore(sessions SessionPool, store risk.Store) RiskHandler {
	return RiskBridge{Inner: risk.NewHandler(sessions).WithStore(store)}
}

var _ RiskHandler = RiskBridge{}
