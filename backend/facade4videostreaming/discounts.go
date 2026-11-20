package facade4videostreaming

import (
	"context"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// DiscountClaim is the first-purchase discount claim stored on a channel.
type DiscountClaim = dbo4videostreaming.DiscountClaim

// DiscountChannel names the channel a claim was made for.
type DiscountChannel = dbo4videostreaming.DiscountChannel

// Claim kinds, rails and statuses, re-exported for host adapters.
const (
	DiscountKindVoucher    = dbo4videostreaming.DiscountKindVoucher
	DiscountKindCode       = dbo4videostreaming.DiscountKindCode
	DiscountRailDirect     = dbo4videostreaming.DiscountRailDirect
	DiscountRailHosted     = dbo4videostreaming.DiscountRailHosted
	DiscountStatusReserved = dbo4videostreaming.DiscountStatusReserved
	DiscountStatusConsumed = dbo4videostreaming.DiscountStatusConsumed
	DiscountStatusReleased = dbo4videostreaming.DiscountStatusReleased
)

// validDocID rejects what Firestore refuses as a document ID.
func validDocID(id string) bool {
	return id != "" && len(id) <= 1500 && id != "." && id != ".." &&
		!strings.Contains(id, "/") && !(strings.HasPrefix(id, "__") && strings.HasSuffix(id, "__"))
}

func validChannelRef(platform, channelID string) error {
	if !validDocID(platform) || !validDocID(channelID) {
		return dto4videostreaming.Invalid("discount: platform and channelID must be valid document IDs")
	}
	return nil
}

// ReadChannelFirstDiscountTx reads the channel's first-purchase discount claim
// for productID inside the caller's transaction. The bool reports whether the
// channel exists: true for a verified channel, and for a tombstone or pending
// channel only while it holds a live claim for productID (consumed, or reserved
// and not expired); such a channel never reads as eligible. The claim is nil when the channel has none for
// the product. Call it before any write in tx (Firestore reads-before-writes).
func ReadChannelFirstDiscountTx(ctx context.Context, tx dal.ReadSession, platform, channelID, productID string) (*DiscountClaim, bool, error) {
	if err := dbo4videostreaming.ValidateDiscountProductID(productID); err != nil {
		return nil, false, dto4videostreaming.Invalid("%v", err)
	}
	if err := validChannelRef(platform, channelID); err != nil {
		return nil, false, err
	}
	rec, ch := d.NewChannelRecord(d.ChannelRef{Platform: platform, ChannelID: channelID})
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, unavailable(err)
	}
	claim, ok := ch.FirstDiscounts[productID]
	if ch.IsVerified() {
		if !ok {
			return nil, true, nil
		}
		return &claim, true, nil
	}
	// A tombstone (deleted channel) or an unverified pending channel is never an
	// eligible channel: it exists for this check only while it holds a LIVE
	// claim for the product (so the checkout sees it and can settle it). A
	// non-live claim is still returned, with exists == false.
	if !ok {
		return nil, false, nil
	}
	return &claim, claim.IsLive(time.Now().UTC()), nil
}

// WriteChannelFirstDiscountTx stores claim at firstDiscounts.<productID> of an
// existing channel (callers must have seen exists == true from
// ReadChannelFirstDiscountTx) inside the caller's transaction, touching nothing else. It
// issues no read (so it may follow other writes); a missing channel is
// ErrChannelNotFound. The claim must name the same channel.
func WriteChannelFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, platform, channelID, productID string, claim DiscountClaim) error {
	if err := dbo4videostreaming.ValidateDiscountProductID(productID); err != nil {
		return dto4videostreaming.Invalid("%v", err)
	}
	if err := claim.Validate(); err != nil {
		return dto4videostreaming.Invalid("%v", err)
	}
	if err := validChannelRef(platform, channelID); err != nil {
		return err
	}
	if claim.Channel.Platform != platform || claim.Channel.ChannelID != channelID {
		return dto4videostreaming.Invalid("discount: claim.channel does not match the channel")
	}
	ref := d.ChannelRef{Platform: platform, ChannelID: channelID}
	path := update.FieldPath{"firstDiscounts", productID}
	if err := tx.Update(ctx, d.NewChannelKey(ref), []update.Update{update.ByFieldPath(path, claim)}); err != nil {
		if record.IsNotFound(err) {
			return dto4videostreaming.ErrChannelNotFound
		}
		return unavailable(err)
	}
	return nil
}
