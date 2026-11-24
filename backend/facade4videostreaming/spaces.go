package facade4videostreaming

import (
	"context"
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

func channelLink(ref d.ChannelRef, ch *dbo4videostreaming.ChannelDbo) ChannelLink {
	return ChannelLink{Platform: ref.Platform, ChannelID: ref.ChannelID, Handle: ch.Handle}
}

// LinkSpace lets a Space stream to the channel (at most 20 Spaces per
// channel, at most 5 channels per Space, else ErrLimitReached). The
// caller must own the channel AND be owner or admin of the Space. One
// transaction writes channel.spaces[spaceID], the Space-side copy (through
// the mandatory SpaceChannelLinks port) and a space_linked row.
func (f *Facade) LinkSpace(ctx context.Context, userID string, req dto4videostreaming.SpaceLinkRequest) error {
	if err := validUser(userID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	if f.o.SpaceLinks == nil {
		return unavailableBy(dto4videostreaming.CauseNotBound, errNoLinks)
	}
	if err := f.requireSpaceManager(ctx, userID, req.SpaceID); err != nil {
		return err
	}
	ref := youtubeRef(req.ChannelID)
	return f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		rec, ch, err := ownedChannel(ctx, tx, userID, ref)
		if err != nil {
			return err
		}
		if _, linked := ch.Spaces[req.SpaceID]; linked {
			return nil
		}
		if len(ch.Spaces) >= c.MaxLinkedSpaces {
			return dto4videostreaming.ErrLimitReached
		}
		others, err := queryAll(ctx, tx, d.SelectChannelsWhereContains(c.PlatformYouTube, "spaceIDs", req.SpaceID))
		if err != nil {
			return err
		}
		// Bounded race, accepted (review r2 N5): two LinkSpace calls on two
		// different channels for the same Space can both read 4 and both
		// commit, leaving 6; Firestore does not lock a query range. Rare,
		// bounded by concurrent owners, and the next link is refused.
		if len(others) >= c.MaxSpaceChannels {
			return dto4videostreaming.ErrLimitReached
		}
		if err := f.o.SpaceLinks.LinkChannel(ctx, tx, req.SpaceID, channelLink(ref, ch)); err != nil {
			return unavailableBy(dto4videostreaming.CauseSpaceLinks, err)
		}
		spaces := map[string]dbo4videostreaming.SpaceLink{req.SpaceID: {LinkedAt: now, LinkedByUserID: userID}}
		for id, link := range ch.Spaces {
			spaces[id] = link
		}
		ch.Spaces = spaces
		ch.SyncIndexes()
		touch(ch, userID, now)
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		ev := dbo4videostreaming.NewEvent(c.ActionSpaceLinked, userID, now)
		ev.SpaceID = req.SpaceID
		return f.insertEvent(ctx, tx, ref, ev)
	})
}

// UnlinkSpace stops a Space streaming to the channel. A channel owner or the
// Space's owner may do it. Shows keep their channel reference; go-live then
// answers channel_not_linked.
func (f *Facade) UnlinkSpace(ctx context.Context, userID string, req dto4videostreaming.SpaceLinkRequest) error {
	if err := validUser(userID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	if f.o.SpaceLinks == nil {
		return unavailableBy(dto4videostreaming.CauseNotBound, errNoLinks)
	}
	spaceOwner, rolesErr := f.isSpaceManager(ctx, userID, req.SpaceID, true)
	ref := youtubeRef(req.ChannelID)
	return f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		rec, ch, err := getChannel(ctx, tx, ref)
		if err != nil {
			return err
		}
		if !ch.IsOwner(userID) && !spaceOwner {
			if rolesErr != nil {
				return rolesErr
			}
			return dto4videostreaming.ErrForbidden
		}
		if _, linked := ch.Spaces[req.SpaceID]; !linked {
			return nil
		}
		if err := f.o.SpaceLinks.UnlinkChannel(ctx, tx, []string{req.SpaceID}, channelLink(ref, ch)); err != nil {
			return unavailableBy(dto4videostreaming.CauseSpaceLinks, err)
		}
		return f.writeUnlink(ctx, tx, ref, rec, ch, req.SpaceID, userID, now)
	})
}

// writeUnlink removes one Space from a channel read in tx and appends the row.
func (f *Facade) writeUnlink(ctx context.Context, tx dal.ReadwriteTransaction, ref d.ChannelRef, rec record.Record, ch *dbo4videostreaming.ChannelDbo, spaceID, userID string, now time.Time) error {
	spaces := map[string]dbo4videostreaming.SpaceLink{}
	for id, link := range ch.Spaces {
		if id != spaceID {
			spaces[id] = link
		}
	}
	ch.Spaces = spaces
	ch.SyncIndexes()
	touch(ch, userID, now)
	if err := tx.Set(ctx, rec); err != nil {
		return unavailable(err)
	}
	ev := dbo4videostreaming.NewEvent(c.ActionSpaceUnlinked, userID, now)
	ev.SpaceID = spaceID
	return f.insertEvent(ctx, tx, ref, ev)
}

// ListSpaceChannels lists the verified channels linked to a Space, for the
// show's pickers (contract §4). The caller must be owner or admin of the
// Space. Destinations carry no key material.
func (f *Facade) ListSpaceChannels(ctx context.Context, userID, spaceID string) ([]dto4videostreaming.StreamChannel, error) {
	if err := validUser(userID); err != nil {
		return nil, err
	}
	if err := dto4videostreaming.ValidateRecordID("spaceID", spaceID, c.MaxSpaceIDBytes); err != nil {
		return nil, err
	}
	manager, err := f.isSpaceManager(ctx, userID, spaceID, false)
	if err != nil {
		return nil, err
	}
	if !manager {
		return nil, dto4videostreaming.ErrForbidden
	}
	db, err := f.database(ctx)
	if err != nil {
		return nil, err
	}
	recs, err := queryAll(ctx, db, d.SelectChannelsWhereContains(c.PlatformYouTube, "spaceIDs", spaceID))
	if err != nil {
		return nil, err
	}
	out := []dto4videostreaming.StreamChannel{}
	for _, rec := range recs {
		ch := rec.Data().(*dbo4videostreaming.ChannelDbo) // spaceIDs mirrors spaces; only verified channels link
		ref := youtubeRef(rec.Key().ID.(string))
		dests, bgs, err := f.readChildren(ctx, db, ref)
		if err != nil {
			return nil, err
		}
		sc := dto4videostreaming.StreamChannel{
			Platform: ref.Platform, ChannelID: ref.ChannelID, Title: ch.Title, Handle: ch.Handle,
			VerticalByDefault: ch.VerticalByDefault, Destinations: make([]dto4videostreaming.SavedDestination, 0, len(dests)),
			Backgrounds: f.backgroundOptions(ref, bgs), Presets: f.presetOptions(), Default: ch.DefaultBackground,
		}
		for _, dest := range dests {
			sc.Destinations = append(sc.Destinations, savedDestination(dest.id, dest.dbo))
		}
		out = append(out, sc)
	}
	slices.SortFunc(out, func(a, b dto4videostreaming.StreamChannel) int {
		return strings.Compare(strings.ToLower(a.Title)+a.ChannelID, strings.ToLower(b.Title)+b.ChannelID)
	})
	return out, nil
}

// SpaceDataCleanup is the prepared unlink of a deleted Space from every
// channel linked to it: the shape of sneat-core-modules'
// contract4spaceus.SpaceDataCleanup, for the host's (or qnastage's)
// participant to delegate to. The channels survive; IsEmpty is always true
// because videostreaming keeps no data inside the Space.
type SpaceDataCleanup struct {
	f        *Facade
	spaceID  string
	actor    string
	channels []record.Record
}

// IsEmpty is always true: unlinking leaves nothing of the Space behind.
func (s *SpaceDataCleanup) IsEmpty() bool { return true }

// Channels is the number of channels the cleanup unlinks.
func (s *SpaceDataCleanup) Channels() int { return len(s.channels) }

// DeleteSpaceData writes (only writes) the unlinks and their rows in tx.
func (s *SpaceDataCleanup) DeleteSpaceData(ctx context.Context, tx dal.ReadwriteTransaction) error {
	now := s.f.now()
	for _, rec := range s.channels {
		ch := rec.Data().(*dbo4videostreaming.ChannelDbo)
		ref := youtubeRef(rec.Key().ID.(string))
		if err := s.f.writeUnlink(ctx, tx, ref, rec, ch, s.spaceID, s.actor, now); err != nil {
			return err
		}
	}
	return nil
}

// PrepareSpaceDataCleanup reads (only reads), in the Space-deletion
// transaction, the channels linked to spaceID. The Space-side copies go with
// the Space, so SpaceChannelLinks is not called.
func (f *Facade) PrepareSpaceDataCleanup(ctx context.Context, tx dal.ReadwriteTransaction, spaceID, actorUserID string) (*SpaceDataCleanup, error) {
	if err := dto4videostreaming.ValidateRecordID("spaceID", spaceID, c.MaxSpaceIDBytes); err != nil {
		return nil, err
	}
	if err := validUser(actorUserID); err != nil {
		return nil, err
	}
	recs, err := queryAll(ctx, tx, d.SelectChannelsWhereContains(c.PlatformYouTube, "spaceIDs", spaceID))
	if err != nil {
		return nil, err
	}
	cleanup := &SpaceDataCleanup{f: f, spaceID: spaceID, actor: actorUserID}
	for _, rec := range recs {
		if _, linked := rec.Data().(*dbo4videostreaming.ChannelDbo).Spaces[spaceID]; linked {
			cleanup.channels = append(cleanup.channels, record.NewRecordWithData(d.NewChannelKey(youtubeRef(rec.Key().ID.(string))), rec.Data()))
		}
	}
	return cleanup, nil
}

// UnlinkDeletedSpace runs PrepareSpaceDataCleanup and DeleteSpaceData in a
// transaction of its own, for a host that cleans up after the Space is gone.
// It must NOT be used inside a contract4spaceus participant: bind the
// participant to PrepareSpaceDataCleanup (in its Prepare, reads only) and the
// returned SpaceDataCleanup.DeleteSpaceData (writes only), which run inside the
// Space-deletion transaction.
func (f *Facade) UnlinkDeletedSpace(ctx context.Context, spaceID, actorUserID string) error {
	return f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		cleanup, err := f.PrepareSpaceDataCleanup(ctx, tx, spaceID, actorUserID)
		if err != nil {
			return err
		}
		return cleanup.DeleteSpaceData(ctx, tx)
	})
}
