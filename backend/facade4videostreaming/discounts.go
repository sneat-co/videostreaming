package facade4videostreaming

import (
	"context"
	"strings"
	"unicode/utf8"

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
	return id != "" && len(id) <= 1500 && utf8.ValidString(id) && id != "." && id != ".." &&
		!strings.Contains(id, "/") && (!strings.HasPrefix(id, "__") || !strings.HasSuffix(id, "__"))
}

func validChannelRef(platform, channelID string) error {
	if !validDocID(platform) || !validDocID(channelID) {
		return dto4videostreaming.Invalid("discount: platform and channelID must be valid document IDs")
	}
	return nil
}

// ReadChannelFirstDiscountTx reads the channel document's first-purchase
// discount claim for productID inside the caller's transaction. It reports
// facts, never policy, and reads no clock:
// Results (claim, verified, err):
//   - verified is true only for a verified, usable channel (not a tombstone,
//     not a pending claim, not an absent document);
//   - claim is the product's claim whenever the document holds one (verified,
//     pending or tombstone), whatever its status or expiry, else nil.
//
// Callers judge liveness (DiscountClaim.IsLive with their own clock): a new
// checkout needs verified && (claim == nil || !claim.IsLive(now)); settlement
// and release act on claim != nil whatever verified says. Call it before any
// write in tx (Firestore reads-before-writes).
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
	if !ok {
		return nil, ch.IsVerified(), nil
	}
	return &claim, ch.IsVerified(), nil
}

// WriteChannelFirstDiscountTx stores claim at firstDiscounts.<productID> of an
// existing document (verified, pending or tombstone) inside the caller's transaction, touching nothing else. It
// issues no read (so it may follow other writes); a missing channel is
// ErrChannelNotFound. Writing an unreleased claim also clears expiresAt; a
// released claim leaves it, so a pending channel left with only released
// claims has no TTL until its next mutation (ClaimChannel restores it). The claim must name the same channel.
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
	updates := []update.Update{update.ByFieldPath(update.FieldPath{"firstDiscounts", productID}, claim)}
	if claim.Status != dbo4videostreaming.DiscountStatusReleased {
		// An unreleased claim must never be TTL-erased: drop a pending channel's
		// expiresAt in the same write (a no-op on verified channels and tombstones).
		updates = append(updates, update.DeleteByFieldName("expiresAt"))
	}
	if err := tx.Update(ctx, d.NewChannelKey(ref), updates); err != nil {
		if record.IsNotFound(err) {
			return dto4videostreaming.ErrChannelNotFound
		}
		return unavailable(err)
	}
	return nil
}
