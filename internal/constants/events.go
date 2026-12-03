// Copyright (c) 2026 lingbyte. All rights reserved.

package constants

// Domain event names for pkg/common/eventbus.
const (
	EventRadarScanStarted       = "radar.scan.started"
	EventRadarScanListReady     = "radar.scan.list_ready"
	EventRadarScanEnriching     = "radar.scan.enriching"
	EventRadarScanFinished      = "radar.scan.finished"
	EventRadarScanFailed        = "radar.scan.failed"
	EventRadarMerchantActivity  = "radar.merchant.activity" // new_listing / price_drop / delisted
)
