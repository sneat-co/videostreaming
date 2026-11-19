package api4videostreaming

import (
	"sync"
	"time"
)

// YouTube-touching calls (claim_channel, verify_channel) per user, in this
// process: a token bucket of 5 refilled at 5 a minute, and at most 50 a UTC
// calendar day (a not-found lookup costs quota but holds no claim slot).
const (
	youtubeBurst    = 5
	youtubePerMin   = 5
	youtubePerDay   = 50
	maxLimiterUsers = 10000
)

type bucket struct {
	tokens float64
	at     time.Time
	day    string // UTC date of count
	count  int    // calls on day
}

// limiter is an in-process per-user token bucket.
type limiter struct {
	mu      sync.Mutex
	burst   float64
	perDay  int
	perSec  float64
	now     func() time.Time
	buckets map[string]*bucket
}

func newLimiter(burst, perMinute, perDay int, now func() time.Time) *limiter {
	return &limiter{burst: float64(burst), perSec: float64(perMinute) / 60, perDay: perDay, now: now, buckets: map[string]*bucket{}}
}

// allow takes one token for userID, or reports false when none is left.
func (l *limiter) allow(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	today := now.UTC().Format(time.DateOnly)
	if len(l.buckets) >= maxLimiterUsers { // drop users with a full bucket and no calls today
		for id, b := range l.buckets {
			if l.refill(b, now) >= l.burst && b.day != today {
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
	if b.day != today {
		b.day, b.count = today, 0
	}
	if b.tokens < 1 || b.count >= l.perDay {
		return false
	}
	b.tokens--
	b.count++
	return true
}

func (l *limiter) refill(b *bucket, now time.Time) float64 {
	return min(l.burst, b.tokens+now.Sub(b.at).Seconds()*l.perSec)
}
