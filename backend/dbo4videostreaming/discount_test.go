package dbo4videostreaming

import (
	"strings"
	"testing"
	"time"
)

func claim() DiscountClaim {
	return DiscountClaim{
		Kind: DiscountKindVoucher, CodeID: "V7K2QX9MPA", ReferrerUserID: "uAl", PayerUserID: "uBob",
		Channel: DiscountChannel{Platform: "youtube", ChannelID: "UCbob"}, SpaceID: "sp1",
		AmountOffMinor: 1500, ListMinor: 2900, PaidMinor: 1400, Units: 1, Rail: DiscountRailDirect, ChargeRef: "ch1",
		Status: DiscountStatusReserved, ReservedAt: now, ExpiresAt: now.Add(time.Hour),
	}
}

func TestDiscountClaimValidate(t *testing.T) {
	if err := claim().Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*DiscountClaim){
		"kind":              func(c *DiscountClaim) { c.Kind = "x" },
		"codeID":            func(c *DiscountClaim) { c.CodeID = "" },
		"payer":             func(c *DiscountClaim) { c.PayerUserID = "" },
		"platform":          func(c *DiscountClaim) { c.Channel.Platform = "" },
		"chanID":            func(c *DiscountClaim) { c.Channel.ChannelID = "" },
		"off":               func(c *DiscountClaim) { c.AmountOffMinor = 0 },
		"list":              func(c *DiscountClaim) { c.ListMinor = 0 },
		"paid-neg":          func(c *DiscountClaim) { c.PaidMinor = -1 },
		"paid-sum":          func(c *DiscountClaim) { c.PaidMinor = 1 },
		"units":             func(c *DiscountClaim) { c.Units = 0 },
		"rail":              func(c *DiscountClaim) { c.Rail = "x" },
		"reserved":          func(c *DiscountClaim) { c.ReservedAt = time.Time{} },
		"expires":           func(c *DiscountClaim) { c.ExpiresAt = time.Time{} },
		"window":            func(c *DiscountClaim) { c.ExpiresAt = c.ReservedAt },
		"zero-consumed":     func(c *DiscountClaim) { c.Status, c.ConsumedAt = DiscountStatusConsumed, &time.Time{} },
		"zero-released":     func(c *DiscountClaim) { c.Status, c.ReleasedAt = DiscountStatusReleased, &time.Time{} },
		"reserved+consumed": func(c *DiscountClaim) { c.ConsumedAt = &now },
		"reserved+released": func(c *DiscountClaim) { c.ReleasedAt = &now },
		"consumed+released": func(c *DiscountClaim) { c.Status, c.ConsumedAt, c.ReleasedAt = DiscountStatusConsumed, &now, &now },
		"released+consumed": func(c *DiscountClaim) { c.Status, c.ConsumedAt, c.ReleasedAt = DiscountStatusReleased, &now, &now },
		"self-referral":     func(c *DiscountClaim) { c.ReferrerUserID = c.PayerUserID },
		"status":            func(c *DiscountClaim) { c.Status = "x" },
		"consumed":          func(c *DiscountClaim) { c.Status = DiscountStatusConsumed },
		"released":          func(c *DiscountClaim) { c.Status = DiscountStatusReleased },
	}
	for name, mut := range cases {
		c := claim()
		mut(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	c := claim()
	c.Status, c.ConsumedAt = DiscountStatusConsumed, &now
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c = claim()
	c.Kind = DiscountKindCode
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c = claim()
	c.Status, c.ReleasedAt, c.Rail = DiscountStatusReleased, &now, DiscountRailHosted
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDiscountClaimIsLive(t *testing.T) {
	c := claim()
	if c.IsLive(c.ExpiresAt) {
		t.Error("expiry instant is free")
	}
	if !c.IsLive(now) || c.IsLive(now.Add(2*time.Hour)) {
		t.Error("reserved is live only until expiry")
	}
	c.Status = DiscountStatusConsumed
	if !c.IsLive(now.Add(99 * time.Hour)) {
		t.Error("consumed is always live")
	}
	c.Status = DiscountStatusReleased
	if c.IsLive(now) {
		t.Error("released is free")
	}
}

func TestChannelFirstDiscounts(t *testing.T) {
	ch := verified()
	ch.FirstDiscounts = map[string]DiscountClaim{"askstage": claim()}
	if err := ch.Validate(); err != nil {
		t.Fatal(err)
	}
	ch.FirstDiscounts = map[string]DiscountClaim{"bad.id": claim()}
	if err := ch.Validate(); err == nil || !strings.Contains(err.Error(), "product ID") {
		t.Fatal(err)
	}
	bad := claim()
	bad.Kind = "x"
	wrong := claim()
	wrong.Channel.Platform = "twitch"
	ch.FirstDiscounts = map[string]DiscountClaim{"askstage": wrong}
	if err := ch.Validate(); err == nil || !strings.Contains(err.Error(), "another platform") {
		t.Fatal(err)
	}
	ch.FirstDiscounts = map[string]DiscountClaim{"askstage": bad}
	if err := ch.Validate(); err == nil || !strings.Contains(err.Error(), "firstDiscounts[askstage]") {
		t.Fatal(err)
	}
}

func TestChannelTombstone(t *testing.T) {
	ch := &ChannelDbo{Platform: "youtube", FirstDiscounts: map[string]DiscountClaim{"askstage": claim()}}
	if !ch.IsTombstone() {
		t.Fatal("platform + claims only is a tombstone")
	}
	if err := ch.Validate(); err != nil {
		t.Fatal(err)
	}
	ch.Platform = "x"
	if err := ch.Validate(); err == nil {
		t.Fatal("tombstone needs the platform")
	}
	if (&ChannelDbo{Platform: "youtube"}).IsTombstone() || verified().IsTombstone() {
		t.Fatal("not tombstones")
	}
	p := pending()
	p.ExpiresAt = nil
	if err := p.Validate(); err == nil {
		t.Fatal("pending needs expiresAt")
	}
	rel := claim()
	rel.Status, rel.ReleasedAt = DiscountStatusReleased, &now
	for _, c := range []DiscountClaim{claim(), rel} {
		p.FirstDiscounts = map[string]DiscountClaim{"askstage": c}
		if err := p.Validate(); err != nil {
			t.Fatal("a pending channel holding claims needs no expiresAt", err)
		}
	}
}

func TestRetainedClaimsAndReservedProductID(t *testing.T) {
	if RetainedClaims(nil) != nil {
		t.Fatal("nil")
	}
	rel := claim()
	rel.Status, rel.ReleasedAt = DiscountStatusReleased, &now
	con := claim()
	con.Status, con.ConsumedAt = DiscountStatusConsumed, &now
	got := RetainedClaims(map[string]DiscountClaim{"a": rel, "b": con, "c": claim()})
	if len(got) != 2 || got["a"].Status != "" {
		t.Fatalf("released dropped, others kept: %v", got)
	}
	if RetainedClaims(map[string]DiscountClaim{"a": rel}) != nil {
		t.Fatal("only released -> nil")
	}
	if ValidateDiscountProductID("__x__") == nil {
		t.Fatal("reserved Firestore name")
	}
}
