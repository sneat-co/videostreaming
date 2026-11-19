package api4videostreaming

import (
	"sync"
	"time"
)

// YouTube-touching calls (claim_channel, verify_channel) per user: a token
// bucket of 5, refilled at 5 a minute, in this process.
const (
	youtubeBurst    = 5
	youtubePerMin   = 5
	maxLimiterUsers = 10000
)

type bucket struct {
	tokens float64
	at     time.Time
}

// limiter is an in-process per-user token bucket.
type limiter struct {
	mu      sync.Mutex
	burst   float64
	perSec  float64
	now     func() time.Time
	buckets map[string]*bucket
}

func newLimiter(burst, perMinute int, now func() time.Time) *limiter {
	return &limiter{burst: float64(burst), perSec: float64(perMinute) / 60, now: now, buckets: map[string]*bucket{}}
}

// allow takes one token for userID, or reports false when none is left.
func (l *limiter) allow(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.buckets) >= maxLimiterUsers { // drop users whose bucket refilled
		for id, b := range l.buckets {
			if l.refill(b, now) >= l.burst {
				delete(l.buckets, id)
			}
		}
	}
	b, ok := l.buckets[userID]
	if !ok {
		b = &bucket{tokens: l.burst, at: now}
		l.buckets[userID] = b
	}
	b.tokens, b.at = l.refill(b, now), now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *limiter) refill(b *bucket, now time.Time) float64 {
	return min(l.burst, b.tokens+now.Sub(b.at).Seconds()*l.perSec)
}
