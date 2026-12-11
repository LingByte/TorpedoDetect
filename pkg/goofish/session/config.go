package session

import "time"

// Config drives the persistent browser profile and Chrome bootstrap.
type Config struct {
	ProfileDir         string
	Headless           bool
	CallInterval       time.Duration
	DetailInterval     time.Duration
	UserAgent          string
	ChromePath         string
	AutoDownloadChrome bool
	ChromeCacheDir     string
}
