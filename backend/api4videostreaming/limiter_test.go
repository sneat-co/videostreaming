package api4videostreaming

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	l := newLimiter(5, 5, 50, func() time.Time { return now })
	for i := 0; i < 5; i++ {
		if !l.allow("u") {
			t.Fatalf("call %d refused", i)
		}
	}
	if l.allow("u") {
		t.Fatal("6th call allowed")
	}
	if !l.allow("other") {
		t.Fatal("buckets are per user")
	}
	now = now.Add(12 * time.Second) // one token back
	if !l.allow("u") || l.allow("u") {
		t.Fatal("refill")
	}
	// at the size bound, refilled buckets without calls today are dropped
	for i := 0; i < maxLimiterUsers; i++ {
		l.buckets["x"+strconv.Itoa(i)] = &bucket{tokens: 5, at: now, day: "2026-11-18"}
	}
	l.buckets["today"] = &bucket{tokens: 5, at: now, day: now.Format(time.DateOnly), count: 1}
	l.allow("y")
	if _, kept := l.buckets["today"]; !kept || len(l.buckets) > 4 {
		t.Fatalf("%d buckets kept", len(l.buckets))
	}
}

func TestLimiterDailyCeiling(t *testing.T) {
	now := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	l := newLimiter(5, 5, 50, func() time.Time { return now })
	allowed := 0
	for i := 0; i < 200; i++ {
		now = now.Add(12 * time.Second) // the bucket always has a token
		if l.allow("u") {
			allowed++
		}
	}
	if allowed != 50 {
		t.Fatalf("allowed %d a day, want 50", allowed)
	}
	now = time.Date(2026, 11, 20, 0, 0, 1, 0, time.UTC) // next UTC day
	if !l.allow("u") {
		t.Fatal("the daily count did not reset")
	}
}

func TestClaimRateLimited(t *testing.T) {
	s := newServer(t)
	for i := 0; i < 5; i++ {
		s.call("POST", "claim_channel", "u_alice", `{"channel":"@alexlive"}`)
	}
	code, out := s.call("POST", "verify_channel", "u_alice", `{"channelID":"`+chID+`"}`)
	if code != http.StatusTooManyRequests || out["error"] != "too_many_requests" {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := s.call("POST", "claim_channel", "u_alice", `{"channel":"@alexlive"}`); code != http.StatusTooManyRequests {
		t.Fatalf("claim %d", code)
	}
}
