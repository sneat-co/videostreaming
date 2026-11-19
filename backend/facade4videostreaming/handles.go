package facade4videostreaming

import (
	"context"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// The handles index (ext/videostreaming/platforms/{platform}/handles/{handleLower})
// maps a channel's public @handle to its channel ID. It is written in the same
// transaction as refreshSnippet and is only a hint: ResolveHandle re-checks
// the channel, so a stale document (a renamed handle, a pending channel
// removed by its TTL) answers channel_not_found.

// handleSync is the handles-index change of one snippet refresh. It is read
// (readHandleSync) after the transaction's other reads and written (apply)
// with its writes, keeping Firestore's reads-before-writes order.
type handleSync struct {
	del *record.Key
	set record.Record
}

// readHandleSync reads the handle documents of a channel whose handle goes
// from oldHandle to newHandle. The old document is deleted only when the
// handle changed and it still names this channel. The new one is written
// unless it names another channel and overwrite is false (a claim of an
// unverified channel never takes a handle from another channel; a
// verification does: the latest verify wins).
func readHandleSync(ctx context.Context, tx dal.ReadSession, ref d.ChannelRef, oldHandle, newHandle string, overwrite bool, now time.Time) (handleSync, error) {
	var sync handleSync
	oldLower, newLower := strings.ToLower(oldHandle), strings.ToLower(newHandle)
	if oldLower != "" && oldLower != newLower {
		key, err := ownHandleKey(ctx, tx, ref, oldLower)
		if err != nil {
			return sync, err
		}
		sync.del = key
	}
	want := dbo4videostreaming.HandleDbo{ChannelID: ref.ChannelID, Handle: newHandle, UpdatedAt: now}
	if newLower == "" || want.Validate() != nil {
		// No handle, or one no document can hold (refreshSnippet keeps
		// YouTube's text): the channel is not found by handle until a
		// refresh brings a valid one.
		return sync, nil
	}
	rec, dbo, found, err := getHandle(ctx, tx, ref.Platform, newLower)
	if err != nil {
		return sync, err
	}
	if found && dbo.ChannelID != ref.ChannelID && !overwrite {
		return sync, nil
	}
	*dbo = want
	sync.set = rec
	return sync, nil
}

// apply writes the change read by readHandleSync.
func (s handleSync) apply(ctx context.Context, tx dal.ReadwriteTransaction) error {
	if s.del != nil {
		if err := tx.Delete(ctx, s.del); err != nil {
			return unavailable(err)
		}
	}
	if s.set != nil {
		if err := tx.Set(ctx, s.set); err != nil {
			return unavailable(err)
		}
	}
	return nil
}

// ownHandleKey is the key of the handle document when it names this
// channel, else nil (absent, or another channel's).
func ownHandleKey(ctx context.Context, tx dal.ReadSession, ref d.ChannelRef, handleLower string) (*record.Key, error) {
	rec, dbo, found, err := getHandle(ctx, tx, ref.Platform, handleLower)
	if err != nil || !found || dbo.ChannelID != ref.ChannelID {
		return nil, err
	}
	return rec.Key(), nil
}

// getHandle reads a handle document; found is false when it is absent.
func getHandle(ctx context.Context, tx dal.ReadSession, platform, handleLower string) (record.Record, *dbo4videostreaming.HandleDbo, bool, error) {
	rec, dbo := d.NewHandleRecord(platform, handleLower)
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return rec, dbo, false, nil
		}
		return rec, dbo, false, unavailable(err)
	}
	return rec, dbo, true, nil
}

// ResolveHandle answers the verified channel that currently has a public
// handle, for anyone (no user): 2 point reads, the handle document and the
// channel. handle may come with or without its leading "@" and in any case.
// An unknown platform, a malformed handle, no handle document, a missing or
// unverified channel, or a channel whose handle has since changed all
// answer ErrChannelNotFound.
func (f *Facade) ResolveHandle(ctx context.Context, platform, handle string) (dto4videostreaming.HandleView, error) {
	var view dto4videostreaming.HandleView
	if platform != c.PlatformYouTube {
		return view, dto4videostreaming.ErrChannelNotFound
	}
	if !strings.HasPrefix(handle, "@") {
		handle = "@" + handle
	}
	if _, err := validHandle(handle); err != nil {
		return view, dto4videostreaming.ErrChannelNotFound
	}
	lower := strings.ToLower(handle)
	db, err := f.database(ctx)
	if err != nil {
		return view, err
	}
	_, h, found, err := getHandle(ctx, db, platform, lower)
	if err != nil {
		return view, err
	}
	if !found { // a stored document passed HandleDbo.Validate: its channelID is well formed

		return view, dto4videostreaming.ErrChannelNotFound
	}
	ref := youtubeRef(h.ChannelID)
	_, ch, err := getChannel(ctx, db, ref)
	if err != nil {
		return view, err
	}
	if !ch.IsVerified() || strings.ToLower(ch.Handle) != lower {
		return view, dto4videostreaming.ErrChannelNotFound
	}
	return dto4videostreaming.HandleView{
		Platform: ref.Platform, ChannelID: ref.ChannelID, Handle: ch.Handle, Title: ch.Title,
		SpaceIDs: append([]string{}, ch.SpaceIDs...),
	}, nil
}
