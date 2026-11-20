package facade4videostreaming

import (
	"context"
	"strings"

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
// channel exists. A tombstone (a deleted channel that kept its claims) exists
// and returns its claim; a pending channel holding no claims is absent (its TTL
// would erase one). The claim is nil when the channel has none for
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
	// A tombstone (a deleted channel keeping its claims) exists for this check.
	// A pending channel holding no claims is absent: its TTL would erase one.
	if !ch.IsVerified() && len(ch.FirstDiscounts) == 0 {
		return nil, false, nil
	}
	claim, ok := ch.FirstDiscounts[productID]
	if !ok {
		return nil, true, nil
	}
	return &claim, true, nil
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
