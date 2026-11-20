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
	var c *DiscountClaim
	var ok bool
	err := k.rwTx(func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		c, ok, err = ReadChannelFirstDiscountTx(ctx, tx, "youtube", chID, product)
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
