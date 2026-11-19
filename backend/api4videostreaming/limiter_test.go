package api4videostreaming

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	l := newLimiter(5, 5, func() time.Time { return now })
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
	// at the size bound, refilled buckets are dropped
	for i := 0; i < maxLimiterUsers; i++ {
		l.buckets["x"+strconv.Itoa(i)] = &bucket{tokens: 5, at: now}
	}
	l.allow("y")
	if len(l.buckets) > 3 {
		t.Fatalf("%d buckets kept", len(l.buckets))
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
