package facade4videostreaming

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// DiscountClaim is the first-purchase discount claim stored on a channel.
type DiscountClaim = dbo4videostreaming.DiscountClaim

// ReadChannelFirstDiscountTx reads the channel's first-purchase discount claim
// for productID inside the caller's transaction. The bool reports whether the
// channel exists; the claim is nil when the channel has none for the product.
func ReadChannelFirstDiscountTx(ctx context.Context, tx dal.ReadSession, platform, channelID, productID string) (*DiscountClaim, bool, error) {
	if err := dbo4videostreaming.ValidateDiscountProductID(productID); err != nil {
		return nil, false, dto4videostreaming.Invalid("%v", err)
	}
	_, ch, err := getChannel(ctx, tx, d.ChannelRef{Platform: platform, ChannelID: channelID})
	if errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	claim, ok := ch.FirstDiscounts[productID]
	if !ok {
		return nil, true, nil
	}
	return &claim, true, nil
}

// WriteChannelFirstDiscountTx stores claim at firstDiscounts.<productID> of an
// existing channel inside the caller's transaction, touching nothing else.
func WriteChannelFirstDiscountTx(ctx context.Context, tx dal.ReadwriteTransaction, platform, channelID, productID string, claim DiscountClaim) error {
	if err := dbo4videostreaming.ValidateDiscountProductID(productID); err != nil {
		return dto4videostreaming.Invalid("%v", err)
	}
	if err := claim.Validate(); err != nil {
		return dto4videostreaming.Invalid("%v", err)
	}
	ref := d.ChannelRef{Platform: platform, ChannelID: channelID}
	if _, _, err := getChannel(ctx, tx, ref); err != nil {
		return err
	}
	path := update.FieldPath{"firstDiscounts", productID}
	if err := tx.Update(ctx, d.NewChannelKey(ref), []update.Update{update.ByFieldPath(path, claim)}); err != nil {
		return unavailable(err)
	}
	return nil
}
