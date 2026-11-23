package facade4videostreaming

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func discountClaim(k *kit) DiscountClaim {
	return DiscountClaim{
		Kind: "code", CodeID: "C1", ReferrerUserID: alice, PayerUserID: bob,
		Channel: dbo4videostreaming.DiscountChannel{Platform: "youtube", ChannelID: chID}, SpaceID: space1,
		AmountOffMinor: 1000, ListMinor: 2900, PaidMinor: 1900, Units: 1, Rail: "hosted", ChargeRef: "o1",
		Status: "reserved", ReservedAt: k.now, ExpiresAt: k.now.Add(time.Hour),
	}
}

func (k *kit) rwTx(fn func(ctx context.Context, tx dal.ReadwriteTransaction) error) error {
	return k.db.RunReadwriteTransaction(k.ctx, fn)
}

func (k *kit) readDiscount(product string) (*DiscountClaim, bool, error) {
	return k.readDiscountOf("youtube", chID, product)
}

func (k *kit) readDiscountOf(platform, id string, product ...string) (*DiscountClaim, bool, error) {
	p := "amastage"
	if len(product) > 0 {
		p = product[0]
	}
	var c *DiscountClaim
	var ok bool
	err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		c, ok, err = ReadChannelFirstDiscountTx(ctx, tx, platform, id, p)
		return
	})
	return c, ok, err
}

func TestChannelFirstDiscountReadWrite(t *testing.T) {
	k := newKit(t)
	if c, ok, err := k.readDiscount("amastage"); c != nil || ok || err != nil {
		t.Fatalf("missing channel: %v %v %v", c, ok, err)
	}
	k.verified(chID)
	if c, ok, err := k.readDiscount("amastage"); c != nil || !ok || err != nil {
		t.Fatalf("no claim: %v %v %v", c, ok, err)
	}
	before := mustChannel(t, k)
	claim := discountClaim(k)
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage", claim)
	}); err != nil {
		t.Fatal(err)
	}
	c, ok, err := k.readDiscount("amastage")
	if err != nil || !ok || c == nil || c.CodeID != "C1" || c.PaidMinor != 1900 || !c.ExpiresAt.Equal(claim.ExpiresAt) {
		t.Fatalf("read back: %+v %v %v", c, ok, err)
	}
	// Other products and every other field are untouched.
	if c, _, _ := k.readDiscount("other"); c != nil {
		t.Fatal("other product must be empty")
	}
	after := mustChannel(t, k)
	if after.Title != before.Title || !after.UpdatedAt.Equal(before.UpdatedAt) || len(after.OwnerUserIDs) != len(before.OwnerUserIDs) {
		t.Fatalf("other fields changed: %+v", after)
	}
	// A second product adds an entry and keeps the first.
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "other", claim)
	}); err != nil {
		t.Fatal(err)
	}
	if got := mustChannel(t, k); len(got.FirstDiscounts) != 2 {
		t.Fatalf("want 2 products, got %d", len(got.FirstDiscounts))
	}
}

func mustChannel(t *testing.T, k *kit) *dbo4videostreaming.ChannelDbo {
	t.Helper()
	rec, dbo := d.NewChannelRecord(d.ChannelRef{Platform: "youtube", ChannelID: chID})
	if err := k.db.DB.Get(k.ctx, rec); err != nil {
		t.Fatal(err)
	}
	return dbo
}

func TestChannelFirstDiscountErrors(t *testing.T) {
	k := newKit(t)
	claim := discountClaim(k)
	write := func(platform, id, product string, c DiscountClaim) error {
		return k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return WriteChannelFirstDiscountTx(ctx, tx, platform, id, product, c)
		})
	}
	if err := write("youtube", chID, "amastage", claim); !errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
		t.Fatalf("missing channel: %v", err)
	}
	for _, bad := range [][2]string{{"", chID}, {"youtube", ""}, {"you/tube", chID}, {"youtube", "a/b"}} {
		if err := write(bad[0], bad[1], "amastage", claim); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
			t.Fatalf("bad ref %v: %v", bad, err)
		}
	}
	if _, _, err := k.readDiscountOf("", ""); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("read bad ref: %v", err)
	}
	for _, id := range []string{".", "..", "__x__", strings.Repeat("a", 1501), "\xff"} {
		if err := write("youtube", id, "amastage", claim); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
			t.Fatalf("doc id %q: %v", id, err)
		}
	}
	plat := claim
	plat.Channel.Platform = "twitch"
	if err := write("youtube", chID, "amastage", plat); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("mismatched platform: %v", err)
	}
	other := claim
	other.Channel.ChannelID = chID2
	if err := write("youtube", chID, "amastage", other); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("mismatched channel: %v", err)
	}
	k.verified(chID)
	if err := write("youtube", chID, "a.b", claim); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("bad product: %v", err)
	}
	bad := claim
	bad.Kind = "x"
	if err := write("youtube", chID, "amastage", bad); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("bad claim: %v", err)
	}
	if _, _, err := k.readDiscount("a.b"); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("read bad product: %v", err)
	}
	k.fail("get", 1)
	if _, _, err := k.readDiscount("amastage"); !errors.Is(err, dto4videostreaming.ErrUnavailable) {
		t.Fatalf("read store error: %v", err)
	}
	k.fail("update", 1)
	if err := write("youtube", chID, "amastage", claim); !errors.Is(err, dto4videostreaming.ErrUnavailable) {
		t.Fatalf("update error: %v", err)
	}
}

func TestChannelFirstDiscountPendingAndLifecycle(t *testing.T) {
	k := newKit(t)
	if _, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	if c, ok, err := k.readDiscount("amastage"); c != nil || ok || err != nil {
		t.Fatalf("pending channel must read as absent: %v %v %v", c, ok, err)
	}
	k.verified(chID)
	claim := discountClaim(k)
	write := func(c DiscountClaim) {
		t.Helper()
		if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage", c)
		}); err != nil {
			t.Fatal(err)
		}
	}
	rel := k.now.Add(time.Minute)
	claim.Status, claim.ReleasedAt = "released", &rel
	write(claim)
	claim.Status, claim.ReleasedAt = "reserved", nil
	write(claim)
	claim.Status, claim.ConsumedAt = "consumed", &rel
	write(claim)
	got, _, err := k.readDiscount("amastage")
	if err != nil || got.Status != "consumed" || got.ReleasedAt != nil || got.ConsumedAt == nil {
		t.Fatalf("lifecycle: %+v %v", got, err)
	}
}

// Write issues no read: after another write in the same transaction it must
// not touch Get/Exists (Firestore reads-before-writes).
func TestChannelFirstDiscountWriteIssuesNoRead(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	claim := discountClaim(k)
	err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if _, ok, err := ReadChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage"); err != nil || !ok {
			return errors.New("read")
		}
		rec, dbo := d.NewHandleRecord("youtube", "@zzz")
		dbo.ChannelID, dbo.Handle, dbo.UpdatedAt = chID, "@zzz", k.now
		if err := tx.Set(ctx, rec); err != nil {
			return err
		}
		k.fail("get", 1)
		k.db.op = "get"
		defer func() { k.db.op = "" }()
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage", claim)
	})
	if err != nil || k.db.failed {
		t.Fatalf("write read the store: %v failed=%v", err, k.db.failed)
	}
}

func TestChannelTombstoneLifecycle(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.linked(chID, space1)
	claim := discountClaim(k)
	claim.Status, claim.ConsumedAt = "consumed", &k.now
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage", claim)
	}); err != nil {
		t.Fatal(err)
	}
	req := dto4videostreaming.ChannelRequest{ChannelID: chID}
	k.fail("set", 1)
	if err := k.f.DeleteChannel(k.ctx, alice, req); !errors.Is(err, dto4videostreaming.ErrUnavailable) {
		t.Fatalf("tombstone write failure: %v", err)
	}
	k.fail("", 0)
	if err := k.f.DeleteChannel(k.ctx, alice, req); err != nil {
		t.Fatal(err)
	}
	// The document is only platform + firstDiscounts.
	raw := mustChannel(t, k)
	if raw.Platform != "youtube" || raw.Title != "" || len(raw.OwnerUserIDs) != 0 || len(raw.FirstDiscounts) != 1 || raw.Handle != "" || !raw.IsTombstone() {
		t.Fatalf("tombstone shape: %+v", raw)
	}
	// Hidden from lookups, lists and linking.
	if _, err := k.f.GetChannel(k.ctx, alice, req); !errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
		t.Fatalf("get: %v", err)
	}
	if _, err := k.f.ResolveHandle(k.ctx, "youtube", "@alexlive"); !errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
		t.Fatalf("handle: %v", err)
	}
	if v, err := k.f.ListSpaceChannels(k.ctx, alice, space1); err != nil || len(v) != 0 {
		t.Fatalf("space list: %v %v", v, err)
	}
	if v, err := k.f.ListMyChannels(k.ctx, alice); err != nil || len(v) != 0 {
		t.Fatalf("my channels: %v %v", v, err)
	}
	if err := k.f.LinkSpace(k.ctx, alice, dto4videostreaming.SpaceLinkRequest{ChannelID: chID, SpaceID: space2}); !errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
		t.Fatalf("link: %v", err)
	}
	// The discount check still sees the claim; the channel is not verified.
	c, ok, err := k.readDiscount("amastage")
	if err != nil || ok || c == nil || c.Status != "consumed" {
		t.Fatalf("tombstone read: %+v %v %v", c, ok, err)
	}
	// Another product sees a tombstone as absent, never as eligible.
	if c, ok, err := k.readDiscount("other"); err != nil || ok || c != nil {
		t.Fatalf("other product on a tombstone: %+v %v %v", c, ok, err)
	}
	// A re-claim and re-verify revive the document with the claim intact.
	k.verified(chID)
	k.linked(chID, space1)
	if c, ok, err := k.readDiscount("amastage"); err != nil || !ok || c == nil || c.Status != "consumed" {
		t.Fatalf("revived read: %+v %v %v", c, ok, err)
	}
	if got := mustChannel(t, k); !got.IsVerified() || got.IsTombstone() || len(got.FirstDiscounts) != 1 {
		t.Fatalf("revived: %+v", got)
	}
}

func TestChannelTombstoneRevivePending(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	claim := discountClaim(k)
	claim.Status, claim.ConsumedAt = "consumed", &k.now
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage", claim)
	}); err != nil {
		t.Fatal(err)
	}
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	got := mustChannel(t, k)
	if got.ExpiresAt != nil || len(got.FirstDiscounts) != 1 || got.Verification.Status != "pending" {
		t.Fatalf("pending revival must not TTL-expire: %+v", got)
	}
	if c, ok, _ := k.readDiscount("amastage"); ok || c == nil {
		t.Fatal("claim must be visible, channel unverified, on the revived pending channel")
	}
	if c, ok, _ := k.readDiscount("other"); ok || c != nil {
		t.Fatal("another product must not see a pending channel as eligible")
	}
	// The last claimant leaving deletes it down to a tombstone again.
	if err := k.f.DeleteUserData(k.ctx, bob); err != nil {
		t.Fatal(err)
	}
	if got := mustChannel(t, k); !got.IsTombstone() {
		t.Fatalf("want tombstone: %+v", got)
	}
}

func (k *kit) writeClaim(t *testing.T, c DiscountClaim) {
	t.Helper()
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "amastage", c)
	}); err != nil {
		t.Fatal(err)
	}
}

func (k *kit) docExists(t *testing.T) bool {
	t.Helper()
	rec, _ := d.NewChannelRecord(d.ChannelRef{Platform: "youtube", ChannelID: chID})
	err := k.db.DB.Get(k.ctx, rec)
	return err == nil
}

func TestChannelDeleteDropsReleasedClaims(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	claim := discountClaim(k)
	rel := k.now
	claim.Status, claim.ReleasedAt = "released", &rel
	k.writeClaim(t, claim)
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
	if k.docExists(t) {
		t.Fatal("a channel with only free claims is deleted outright")
	}
}

func TestChannelTombstoneSettlesAndLastOwnerLeaves(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	claim := discountClaim(k)
	k.writeClaim(t, claim)                                   // reserved, live
	if err := k.f.DeleteUserData(k.ctx, alice); err != nil { // last owner leaves mid-checkout
		t.Fatal(err)
	}
	if !mustChannel(t, k).IsTombstone() {
		t.Fatal("want tombstone")
	}
	if c, ok, err := k.readDiscount("amastage"); err != nil || ok || c == nil || c.Status != "reserved" {
		t.Fatalf("live reserved claim stays visible: %+v %v %v", c, ok, err)
	}
	claim.Status, claim.ConsumedAt = "consumed", &k.now // the webhook settles it on the tombstone
	k.writeClaim(t, claim)
	k.verified(chID)
	if c, ok, _ := k.readDiscount("amastage"); !ok || c == nil || c.Status != "consumed" {
		t.Fatalf("settled claim survives the revival: %+v %v", c, ok)
	}
}

func TestPendingChannelWithFreeClaim(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	claim := discountClaim(k)
	k.writeClaim(t, claim)
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
	claim.Status, claim.ReleasedAt = "released", &k.now
	k.writeClaim(t, claim) // released while a tombstone
	c, ok, err := k.readDiscount("amastage")
	if err != nil || ok || c == nil || c.IsLive(k.now) {
		t.Fatalf("free claim on a tombstone: returned, unverified: %+v %v %v", c, ok, err)
	}
	// A re-claim of a channel holding only released claims keeps the pending TTL.
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	got := mustChannel(t, k)
	if got.ExpiresAt == nil || len(got.FirstDiscounts) != 0 {
		t.Fatalf("revival prunes released claims and the pending channel TTL-expires: %+v", got)
	}
	// An unreleased claim written onto it clears the TTL; releasing it later keeps the doc valid.
	claim.Status, claim.ReleasedAt = "consumed", nil
	claim.ConsumedAt = &k.now
	k.writeClaim(t, claim)
	if got := mustChannel(t, k); got.ExpiresAt != nil || len(got.FirstDiscounts) != 1 {
		t.Fatalf("an unreleased claim must clear expiresAt: %+v", got)
	}
	claim.Status, claim.ConsumedAt, claim.ReleasedAt = "released", nil, &k.now
	k.writeClaim(t, claim)
	if got := mustChannel(t, k); got.Validate() != nil {
		t.Fatalf("pending channel with a released claim stays valid: %v", got.Validate())
	}
}

func TestChannelDeleteRetentionRules(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	exp := discountClaim(k)
	exp.ExpiresAt = k.now.Add(time.Second)
	rel := discountClaim(k)
	rel.Status, rel.ReleasedAt = "released", &k.now
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "p1", rel); err != nil {
			return err
		}
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "p2", exp)
	}); err != nil {
		t.Fatal(err)
	}
	if c, ok, _ := k.readDiscount("p1"); !ok || c == nil || c.IsLive(k.now) {
		t.Fatalf("verified channel with a free claim: %+v %v", c, ok)
	}
	k.now = k.now.Add(time.Hour) // p2 expired but unreleased: a late payment can still settle it
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
	got := mustChannel(t, k)
	if !got.IsTombstone() || len(got.FirstDiscounts) != 1 || got.FirstDiscounts["p2"].Status != "reserved" {
		t.Fatalf("tombstone keeps the unreleased claim only: %+v", got.FirstDiscounts)
	}
	if c, ok, _ := k.readDiscount("p2"); ok || c == nil || c.Status != "reserved" {
		t.Fatalf("late settlement still finds it: %+v %v", c, ok)
	}
}
