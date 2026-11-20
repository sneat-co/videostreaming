package facade4videostreaming

import (
	"context"
	"errors"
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
	p := "askstage"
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
	if c, ok, err := k.readDiscount("askstage"); c != nil || ok || err != nil {
		t.Fatalf("missing channel: %v %v %v", c, ok, err)
	}
	k.verified(chID)
	if c, ok, err := k.readDiscount("askstage"); c != nil || !ok || err != nil {
		t.Fatalf("no claim: %v %v %v", c, ok, err)
	}
	before := mustChannel(t, k)
	claim := discountClaim(k)
	if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "askstage", claim)
	}); err != nil {
		t.Fatal(err)
	}
	c, ok, err := k.readDiscount("askstage")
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
	if err := write("youtube", chID, "askstage", claim); !errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
		t.Fatalf("missing channel: %v", err)
	}
	for _, bad := range [][2]string{{"", chID}, {"youtube", ""}, {"you/tube", chID}, {"youtube", "a/b"}} {
		if err := write(bad[0], bad[1], "askstage", claim); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
			t.Fatalf("bad ref %v: %v", bad, err)
		}
	}
	if _, _, err := k.readDiscountOf("", ""); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("read bad ref: %v", err)
	}
	other := claim
	other.Channel.ChannelID = chID2
	if err := write("youtube", chID, "askstage", other); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("mismatched channel: %v", err)
	}
	k.verified(chID)
	if err := write("youtube", chID, "a.b", claim); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("bad product: %v", err)
	}
	bad := claim
	bad.Kind = "x"
	if err := write("youtube", chID, "askstage", bad); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("bad claim: %v", err)
	}
	if _, _, err := k.readDiscount("a.b"); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
		t.Fatalf("read bad product: %v", err)
	}
	k.fail("get", 1)
	if _, _, err := k.readDiscount("askstage"); !errors.Is(err, dto4videostreaming.ErrUnavailable) {
		t.Fatalf("read store error: %v", err)
	}
	k.fail("update", 1)
	if err := write("youtube", chID, "askstage", claim); !errors.Is(err, dto4videostreaming.ErrUnavailable) {
		t.Fatalf("update error: %v", err)
	}
}

func TestChannelFirstDiscountPendingAndLifecycle(t *testing.T) {
	k := newKit(t)
	if _, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	if c, ok, err := k.readDiscount("askstage"); c != nil || ok || err != nil {
		t.Fatalf("pending channel must read as absent: %v %v %v", c, ok, err)
	}
	k.verified(chID)
	claim := discountClaim(k)
	write := func(c DiscountClaim) {
		t.Helper()
		if err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return WriteChannelFirstDiscountTx(ctx, tx, "youtube", chID, "askstage", c)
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
	got, _, err := k.readDiscount("askstage")
	if err != nil || got.Status != "consumed" || got.ReleasedAt != nil || got.ConsumedAt == nil {
		t.Fatalf("lifecycle: %+v %v", got, err)
	}
}
