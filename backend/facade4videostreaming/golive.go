package facade4videostreaming

import (
	"context"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func validateGoLive(req dto4videostreaming.ChannelGoLive) error {
	if err := validUser(req.UserID); err != nil {
		return err
	}
	if err := dto4videostreaming.ValidateRecordID("spaceID", req.SpaceID, c.MaxSpaceIDBytes); err != nil {
		return err
	}
	if err := dto4videostreaming.ValidateRecordID("showID", req.ShowID, c.MaxShowIDBytes); err != nil {
		return err
	}
	if req.Platform != c.PlatformYouTube || dto4videostreaming.ValidateChannelID(req.ChannelID) != nil {
		return dto4videostreaming.ErrChannelNotFound
	}
	if len(req.DestinationIDs) > c.MaxLandscapeTargets+c.MaxPortraitTargets {
		return dto4videostreaming.Invalid("too many destinations")
	}
	for i, id := range req.DestinationIDs {
		if err := dto4videostreaming.ValidateDestinationID(id); err != nil {
			return err
		}
		if slices.Contains(req.DestinationIDs[:i], id) {
			return dto4videostreaming.Invalid("duplicate destination")
		}
	}
	if req.Background.BackgroundID != "" {
		if err := dto4videostreaming.ValidateBackgroundID(req.Background.BackgroundID); err != nil {
			return err
		}
	}
	return req.Background.Validate()
}

// presetURLs resolves a preset (unknown ones fall back to sunrise-soft).
func presetURLs(id string) dto4videostreaming.StreamBackgroundURLs {
	p, ok := c.PresetByID(id)
	if !ok {
		p, _ = c.PresetByID(c.DefaultPresetID)
	}
	return dto4videostreaming.StreamBackgroundURLs{Landscape: p.LandscapeURL, Portrait: p.PortraitURL}
}

// ResolveGoLive returns the decrypted destinations and the background URLs
// of a show going live (contract §4). The caller must be owner or admin of
// the show's Space, and that Space must be linked to the channel
// (ErrChannelNotLinked). Keys are opened in memory only. One transaction
// writes a key_used row per destination (and its lastUsedAt); a key that does
// not open writes key_open_failed and answers ErrStreamKeyUnreadable, as does
// an unknown destination ID. A deleted custom background falls back to the
// sunrise-soft preset.
func (f *Facade) ResolveGoLive(ctx context.Context, req dto4videostreaming.ChannelGoLive) (dto4videostreaming.ResolvedChannelStream, error) {
	var resolved dto4videostreaming.ResolvedChannelStream
	if err := validateGoLive(req); err != nil {
		return resolved, err
	}
	manager, err := f.isSpaceManager(ctx, req.UserID, req.SpaceID, false)
	if err != nil {
		return resolved, err
	}
	if !manager {
		return resolved, dto4videostreaming.ErrForbidden
	}
	if f.o.Sealer == nil {
		return resolved, unavailable(errNoSealer)
	}
	ref := youtubeRef(req.ChannelID)
	var openFailed bool
	err = f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		resolved, openFailed = dto4videostreaming.ResolvedChannelStream{}, false
		now := f.now()
		_, ch, err := getChannel(ctx, tx, ref)
		if err != nil {
			return err
		}
		if _, linked := ch.Spaces[req.SpaceID]; !linked || !ch.IsVerified() {
			return dto4videostreaming.ErrChannelNotLinked
		}
		ids := req.DestinationIDs
		if len(ids) == 0 {
			ids = slices.Clone(ch.DefaultDestinationIDs.Landscape)
			if ch.VerticalByDefault && ch.DefaultDestinationIDs.Portrait != "" {
				ids = append(ids, ch.DefaultDestinationIDs.Portrait)
			}
		}
		if len(ids) == 0 {
			return dto4videostreaming.Invalid("no destination")
		}
		recs := make([]record.Record, len(ids))
		dests := make([]*dbo4videostreaming.DestinationDbo, len(ids))
		for i, id := range ids {
			recs[i], dests[i] = d.NewDestinationRecord(ref, id)
		}
		if err := tx.GetMulti(ctx, recs); err != nil {
			return unavailable(err)
		}
		landscape, portrait := 0, 0
		for _, rec := range recs {
			if !rec.Exists() {
				return dto4videostreaming.ErrStreamKeyUnreadable
			}
			if rec.Data().(*dbo4videostreaming.DestinationDbo).Orientation == c.OrientationPortrait {
				portrait++
			} else {
				landscape++
			}
		}
		if landscape == 0 || landscape > c.MaxLandscapeTargets || portrait > c.MaxPortraitTargets {
			return dto4videostreaming.Invalid("one or two landscape and at most one portrait destination")
		}
		background, err := f.resolveBackground(ctx, tx, ref, ch, req.Background)
		if err != nil {
			return err
		}
		// Every read is done; open the keys, then write.
		targets := make([]dto4videostreaming.StreamTarget, len(ids))
		failed := ""
		for i, dest := range dests {
			plaintext, err := f.o.Sealer.Open(binding(ref, ids[i], dest.KeyVersion), SecretEnvelope(dest.KeyEnvelope))
			if err != nil {
				failed = ids[i]
				break
			}
			targets[i] = dto4videostreaming.StreamTarget{URL: dest.IngestURL, Key: dto4videostreaming.Secret(plaintext)}
			clear(plaintext)
		}
		if failed != "" {
			openFailed = true
			ev := dbo4videostreaming.NewEvent(c.ActionKeyOpenFailed, req.UserID, now)
			ev.DestinationID, ev.SpaceID, ev.ShowID = failed, req.SpaceID, req.ShowID
			return f.insertEvent(ctx, tx, ref, ev)
		}
		for i, dest := range dests {
			dest.LastUsedAt, dest.LastUsedShowID = &now, req.ShowID
			if err := tx.Set(ctx, recs[i]); err != nil {
				return unavailable(err)
			}
			ev := dbo4videostreaming.NewEvent(c.ActionKeyUsed, req.UserID, now)
			ev.DestinationID, ev.KeyLast4, ev.KeyVersion = ids[i], dest.KeyLast4, dest.KeyVersion
			ev.SpaceID, ev.ShowID = req.SpaceID, req.ShowID
			if err := f.insertEvent(ctx, tx, ref, ev); err != nil {
				return err
			}
			if dest.Orientation == c.OrientationPortrait {
				resolved.Portrait = &targets[i]
			} else {
				resolved.Landscape = append(resolved.Landscape, targets[i])
			}
		}
		resolved.Background = background
		return nil
	})
	if err != nil {
		return dto4videostreaming.ResolvedChannelStream{}, err
	}
	if openFailed {
		return dto4videostreaming.ResolvedChannelStream{}, dto4videostreaming.ErrStreamKeyUnreadable
	}
	return resolved, nil
}

// resolveBackground turns a show's choice (or the channel default) into
// URLs; a missing custom background, or no media library, falls back to
// the default preset.
func (f *Facade) resolveBackground(ctx context.Context, tx dal.ReadSession, ref d.ChannelRef, ch *dbo4videostreaming.ChannelDbo, choice dto4videostreaming.BackgroundChoice) (dto4videostreaming.StreamBackgroundURLs, error) {
	if choice.IsEmpty() {
		choice = ch.DefaultBackground
	}
	if choice.BackgroundID == "" || f.o.Media == nil {
		return presetURLs(choice.Preset), nil
	}
	rec, bg := d.NewBackgroundRecord(ref, choice.BackgroundID)
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return presetURLs(c.DefaultPresetID), nil
		}
		return dto4videostreaming.StreamBackgroundURLs{}, unavailable(err)
	}
	opt := f.backgroundOption(choice.BackgroundID, bg)
	return dto4videostreaming.StreamBackgroundURLs{Landscape: opt.LandscapeURL, Portrait: opt.PortraitURL}, nil
}
