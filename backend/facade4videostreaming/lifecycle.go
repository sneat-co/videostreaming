package facade4videostreaming

import (
	"context"
	"errors"
	"reflect"
	"slices"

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
	var mediaTargets []MediaTarget
	err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		mediaTargets = nil
		chRec, ch, err := getChannel(ctx, tx, ref)
		if err != nil {
			return err
		}
		if checkOwner && !ch.IsOwner(userID) {
			return dto4videostreaming.ErrForbidden
		}
		destKeys, err := queryAll(ctx, tx, d.SelectKeys(d.NewDestinationsRef(ref)))
		if err != nil {
			return err
		}
		bgKeys, err := queryAll(ctx, tx, d.SelectKeys(d.NewBackgroundsRef(ref)))
		if err != nil {
			return err
		}
		if f.o.SpaceLinks != nil && len(ch.SpaceIDs) > 0 {
			if err := f.o.SpaceLinks.UnlinkChannel(ctx, tx, slices.Clone(ch.SpaceIDs), channelLink(ref, ch)); err != nil {
				return unavailable(err)
			}
		}
		keys := []*record.Key{chRec.Key()}
		for _, r := range destKeys {
			keys = append(keys, d.NewDestinationKey(ref, r.Key().ID.(string)))
		}
		for _, r := range bgKeys {
			id := r.Key().ID.(string)
			keys = append(keys, d.NewBackgroundKey(ref, id))
			mediaTargets = append(mediaTargets, mediaTarget(ref, id))
		}
		if err := tx.DeleteMulti(ctx, keys); err != nil {
			return unavailable(err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if f.o.Media != nil {
		for _, target := range mediaTargets {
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

// leaveChannel removes userID's ownership and claim from one channel.
func (f *Facade) leaveChannel(ctx context.Context, userID string, ref d.ChannelRef) error {
	var deleteAll bool
	err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		deleteAll = false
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
		switch {
		case owner && len(ch.OwnerUserIDs) == 1, !ch.IsVerified() && claimant && len(ch.Verification.Claims) == 1:
			deleteAll = true
			return nil
		case owner:
			ch.OwnerUserIDs = slices.DeleteFunc(slices.Clone(ch.OwnerUserIDs), func(id string) bool { return id == userID })
			touch(ch, userID, now)
			if err := tx.Set(ctx, chRec); err != nil {
				return unavailable(err)
			}
			ev := dbo4videostreaming.NewEvent(c.ActionOwnerRemoved, userID, now)
			ev.UserID = userID
			return f.insertEvent(ctx, tx, ref, ev)
		case claimant:
			claims := map[string]dbo4videostreaming.Claim{}
			for uid, cl := range ch.Verification.Claims {
				if uid != userID {
					claims[uid] = cl
				}
			}
			ch.Verification.Claims = claims
			ch.SyncIndexes()
			if err := tx.Set(ctx, chRec); err != nil {
				return unavailable(err)
			}
		}
		return nil
	})
	if err != nil || !deleteAll {
		return err
	}
	return f.deleteChannel(ctx, userID, ref, false)
}
