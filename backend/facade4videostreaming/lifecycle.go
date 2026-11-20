package facade4videostreaming

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// eventsBatch bounds the audit rows deleted per transaction (Firestore
// allows 500 writes).
const eventsBatch = 400

const stringKind = reflect.String

// DeleteChannel deletes a channel the caller owns: in one transaction its
// destinations (the ciphertext goes with them), backgrounds, the channel
// record and every Space link (Space-side copies through SpaceChannelLinks);
// then the background media links and, in batches, the audit rows. Shows
// keep a dangling reference; go-live answers channel_not_found.
func (f *Facade) DeleteChannel(ctx context.Context, userID string, req dto4videostreaming.ChannelRequest) error {
	if err := validUser(userID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	return f.deleteChannel(ctx, userID, youtubeRef(req.ChannelID), true)
}

func (f *Facade) deleteChannel(ctx context.Context, userID string, ref d.ChannelRef, checkOwner bool) error {
	var mediaTargets []mediaRelease
	err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		chRec, ch, err := getChannel(ctx, tx, ref)
		if err != nil {
			return err
		}
		if checkOwner && !ch.IsOwner(userID) {
			return dto4videostreaming.ErrForbidden
		}
		mediaTargets, err = f.deleteChannelTx(ctx, tx, ref, chRec, ch)
		return err
	})
	if err != nil {
		return err
	}
	return f.afterChannelDeleted(ctx, userID, ref, mediaTargets)
}

// deleteChannelTx deletes a channel read in tx with its destinations,
// backgrounds and handles document (when it still names the channel) and
// unlinks its Spaces; it returns the media links to release.
func (f *Facade) deleteChannelTx(ctx context.Context, tx dal.ReadwriteTransaction, ref d.ChannelRef, chRec record.Record, ch *dbo4videostreaming.ChannelDbo) ([]mediaRelease, error) {
	destKeys, err := queryAll(ctx, tx, d.SelectKeys(d.NewDestinationsRef(ref)))
	if err != nil {
		return nil, err
	}
	bgRecs, err := queryAll(ctx, tx, d.SelectChildren[dbo4videostreaming.BackgroundDbo](d.NewBackgroundsRef(ref)))
	if err != nil {
		return nil, err
	}
	var handleKey *record.Key
	if ch.Handle != "" { // the channel's handles document, when it still names it
		if handleKey, err = ownHandleKey(ctx, tx, ref, strings.ToLower(ch.Handle)); err != nil {
			return nil, err
		}
	}
	if len(ch.SpaceIDs) > 0 {
		if f.o.SpaceLinks == nil {
			return nil, unavailableBy(dto4videostreaming.CauseNotBound, errNoLinks)
		}
		if err := f.o.SpaceLinks.UnlinkChannel(ctx, tx, slices.Clone(ch.SpaceIDs), channelLink(ref, ch)); err != nil {
			return nil, unavailableBy(dto4videostreaming.CauseSpaceLinks, err)
		}
	}
	var keys []*record.Key
	if anyLive(ch.FirstDiscounts, f.now()) { // keep a tombstone: platform + firstDiscounts only; free claims need no mark
		tomb := &dbo4videostreaming.ChannelTombstone{Platform: ch.Platform, FirstDiscounts: ch.FirstDiscounts}
		if err := tx.Set(ctx, record.NewRecordWithData(chRec.Key(), tomb)); err != nil {
			return nil, unavailable(err)
		}
	} else {
		keys = append(keys, chRec.Key())
	}
	if handleKey != nil {
		keys = append(keys, handleKey)
	}
	var targets []mediaRelease
	for _, r := range destKeys {
		keys = append(keys, d.NewDestinationKey(ref, r.Key().ID.(string)))
	}
	for _, r := range bgRecs {
		id := r.Key().ID.(string)
		keys = append(keys, d.NewBackgroundKey(ref, id))
		targets = append(targets, mediaRelease{mediaID: r.Data().(*dbo4videostreaming.BackgroundDbo).MediaID, target: mediaTarget(ref, id)})
	}
	if err := tx.DeleteMulti(ctx, keys); err != nil {
		return nil, unavailable(err)
	}
	return targets, nil
}

// afterChannelDeleted releases media links (as the acting user; a failure
// is logged and leaves the asset referenced) and purges the audit rows.
func (f *Facade) afterChannelDeleted(ctx context.Context, userID string, ref d.ChannelRef, targets []mediaRelease) error {
	if f.o.Media != nil {
		for _, target := range targets {
			f.unlinkMedia(ctx, userID, target)
		}
	}
	return f.deleteEvents(ctx, ref)
}

// deleteEvents removes a deleted channel's audit rows in batches; the TTL
// on expiresAt is the backstop if this is interrupted.
func (f *Facade) deleteEvents(ctx context.Context, ref d.ChannelRef) error {
	q := dal.NewQueryBuilder(dal.From(d.NewEventsRef(ref))).Limit(eventsBatch).SelectKeysOnly(stringKind)
	for {
		var n int
		err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			recs, err := queryAll(ctx, tx, q)
			if err != nil {
				return err
			}
			n = len(recs)
			keys := make([]*record.Key, 0, n)
			for _, r := range recs {
				keys = append(keys, d.NewEventKey(ref, r.Key().ID.(string)))
			}
			if n == 0 {
				return nil
			}
			if err := tx.DeleteMulti(ctx, keys); err != nil {
				return unavailable(err)
			}
			return nil
		})
		if err != nil || n < eventsBatch {
			return err
		}
	}
}

// DeleteUserData removes a user from videostreaming (account deletion,
// GDPR): they leave every channel they own (a channel whose last owner they
// were is deleted with everything in it) and every pending claim is
// withdrawn (a pending channel left with no claim is deleted). Audit rows
// keep only user IDs and expire by TTL.
func (f *Facade) DeleteUserData(ctx context.Context, userID string) error {
	if err := validUser(userID); err != nil {
		return err
	}
	db, err := f.database(ctx)
	if err != nil {
		return err
	}
	owned, err := queryAll(ctx, db, d.SelectChannelsWhereContains(c.PlatformYouTube, "ownerUserIDs", userID))
	if err != nil {
		return err
	}
	claimed, err := queryAll(ctx, db, d.SelectChannelsWhereContains(c.PlatformYouTube, "claimantUserIDs", userID))
	if err != nil {
		return err
	}
	for _, rec := range append(owned, claimed...) {
		if err := f.leaveChannel(ctx, userID, youtubeRef(rec.Key().ID.(string))); err != nil {
			return err
		}
	}
	return nil
}

// leaveChannel removes userID's ownership and claim from one channel in one
// transaction; when they are its only member (sole owner, or only claimant
// of a pending channel) the same transaction deletes the channel, so a
// member added meanwhile is never deleted with it.
func (f *Facade) leaveChannel(ctx context.Context, userID string, ref d.ChannelRef) error {
	var deleted bool
	var targets []mediaRelease
	err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		deleted, targets = false, nil
		now := f.now()
		chRec, ch, err := getChannel(ctx, tx, ref)
		if errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
			return nil // already gone
		}
		if err != nil {
			return err
		}
		owner := slices.Contains(ch.OwnerUserIDs, userID)
		_, claimant := ch.Verification.Claims[userID]
		if owner && len(ch.OwnerUserIDs) == 1 || !ch.IsVerified() && claimant && len(ch.Verification.Claims) == 1 {
			deleted = true
			targets, err = f.deleteChannelTx(ctx, tx, ref, chRec, ch)
			return err
		}
		claims := ch.Verification.Claims
		if claimant {
			claims = map[string]dbo4videostreaming.Claim{}
			for uid, cl := range ch.Verification.Claims {
				if uid != userID {
					claims[uid] = cl
				}
			}
		}
		setClaims(ch, claims)
		if owner {
			removeOwner(ch, userID)
		}
		ch.SyncIndexes()
		touch(ch, userID, now)
		if err := tx.Set(ctx, chRec); err != nil {
			return unavailable(err)
		}
		if !owner {
			return nil
		}
		ev := dbo4videostreaming.NewEvent(c.ActionOwnerRemoved, userID, now)
		ev.UserID, ev.Reason = userID, c.ReasonLeft
		return f.insertEvent(ctx, tx, ref, ev)
	})
	if err != nil || !deleted {
		return err
	}
	return f.afterChannelDeleted(ctx, userID, ref, targets)
}

// anyLive reports a consumed or unexpired reserved claim: the only ones a
// tombstone must keep (a released or expired claim leaves the channel free).
func anyLive(claims map[string]dbo4videostreaming.DiscountClaim, now time.Time) bool {
	for _, cl := range claims {
		if cl.IsLive(now) {
			return true
		}
	}
	return false
}
