// Copyright (c) 2026 lingbyte. All rights reserved.

// Package scheduler is the crawler timed-task engine:
//
//	cron | interval | at (one-shot) | once (ASAP)
//
// Features: persist + restart recover, miss skip/catch_up, TriggerNow,
// enable/disable, max runs. Fires into a Dispatch callback (usually WorkPool.Submit).
package scheduler
