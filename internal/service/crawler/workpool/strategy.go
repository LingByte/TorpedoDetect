// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

// AdmitPolicy decides what happens when the ready queue is at capacity.
type AdmitPolicy string

const (
	// AdmitReject refuses the new job immediately (ErrQueueFull / JobRejected).
	AdmitReject AdmitPolicy = "reject"
	// AdmitBlock waits until a ready slot opens (or context / pool stop).
	AdmitBlock AdmitPolicy = "block"
	// AdmitOverflow parks the job in an overflow buffer (persisted as queued/paused-capable).
	// When ready has room, overflow is promoted FIFO within priority.
	AdmitOverflow AdmitPolicy = "overflow"
)

func (p AdmitPolicy) normalize() AdmitPolicy {
	switch p {
	case AdmitBlock, AdmitOverflow:
		return p
	default:
		return AdmitReject
	}
}
