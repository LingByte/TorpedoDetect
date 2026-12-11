package session

import (
	"math/rand"
	"time"
)

// ThrottleDetail waits DetailInterval (+ jitter). Call under WithLock.
func (s *Session) ThrottleDetail() {
	base := s.cfg.DetailInterval
	if base <= 0 {
		base = 2500 * time.Millisecond
	}
	jitter := time.Duration(0)
	if base > time.Second {
		jitter = time.Duration(rand.Int63n(int64(base / 2)))
	}
	wait := base + jitter - time.Since(s.lastCall)
	if wait > 0 {
		time.Sleep(wait)
	}
	s.lastCall = time.Now()
}
