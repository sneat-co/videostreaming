package facade4videostreaming

import (
	"context"
	"errors"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func mediaTarget(ref d.ChannelRef, backgroundID string) MediaTarget {
	return MediaTarget{Scope: c.MediaTargetScope, Type: c.MediaTargetType, ID: ref.MediaTargetID(backgroundID)}
}

// checkAsset applies the background limits to the finalized media record
// (no re-fetch of the image): the caller's own public, ready JPEG or PNG of
// at most 8 MB, at least 1920x1080 / 1080x1920 and at most 4096 on the long
// side.
func checkAsset(userID string, asset MediaAsset) error {
	switch {
	case asset.CreatedBy != userID:
		return dto4videostreaming.ErrForbidden
	case asset.Status != c.MediaStatusReady:
		return errors.Join(dto4videostreaming.ErrBackgroundInvalid, errors.New("media is not finalized"))
	case asset.Access != c.MediaAccessPub:
		return errors.Join(dto4videostreaming.ErrBackgroundInvalid, errors.New("media must be public"))
	case asset.ContentType != c.ContentTypeJPEG && asset.ContentType != c.ContentTypePNG:
		return errors.Join(dto4videostreaming.ErrBackgroundInvalid, errors.New("JPEG or PNG only"))
	case asset.Size <= 0 || asset.Size > c.MaxBackgroundBytes:
		return errors.Join(dto4videostreaming.ErrBackgroundInvalid, errors.New("at most 8 MB"))
	}
	if err := dbo4videostreaming.ValidateImageSize(asset.Width, asset.Height); err != nil {
		return errors.Join(dto4videostreaming.ErrBackgroundInvalid, err)
	}
	return nil
}

// AddBackground adds a finished media upload as one of the channel's custom
// backgrounds (at most 5). It adds the durable media link first (idempotent
// by request ID), then writes the background and its row in one
// transaction; if that transaction fails the link is removed again.
func (f *Facade) AddBackground(ctx context.Context, userID string, req dto4videostreaming.AddBackgroundRequest) (dto4videostreaming.BackgroundOption, error) {
	var opt dto4videostreaming.BackgroundOption
	if err := validUser(userID); err != nil {
		return opt, err
	}
	if err := req.Validate(); err != nil {
		return opt, err
	}
	if f.o.Media == nil {
		return opt, unavailable(errNoMedia)
	}
	ref := youtubeRef(req.ChannelID)
	db, err := f.database(ctx)
	if err != nil {
		return opt, err
	}
	if _, _, err := ownedChannel(ctx, db, userID, ref); err != nil {
		return opt, err
	}
	asset, err := f.o.Media.Asset(ctx, req.MediaID)
	if errors.Is(err, ErrMediaNotFound) {
		return opt, errors.Join(dto4videostreaming.ErrBackgroundInvalid, err)
	}
	if err != nil {
		return opt, unavailable(err)
	}
	if err := checkAsset(userID, asset); err != nil {
		return opt, err
	}
	bgID := f.newBackgroundID()
	target := mediaTarget(ref, bgID)
	if err := f.o.Media.Link(ctx, userID, "videostreaming-"+target.ID, req.MediaID, target, c.MediaRole); err != nil {
		return opt, unavailable(err)
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Background"
	}
	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		if _, _, err := ownedChannel(ctx, tx, userID, ref); err != nil {
			return err
		}
		keys, err := queryAll(ctx, tx, d.SelectKeys(d.NewBackgroundsRef(ref)))
		if err != nil {
			return err
		}
		if len(keys) >= c.MaxBackgrounds {
			return dto4videostreaming.ErrLimitReached
		}
		rec, bg := d.NewBackgroundRecord(ref, bgID)
		*bg = dbo4videostreaming.BackgroundDbo{
			Title: title, MediaID: req.MediaID, Width: asset.Width, Height: asset.Height,
			Focus: req.Focus, CreatedAt: now, CreatedByUserID: userID,
		}
		if err := tx.Insert(ctx, rec); err != nil {
			return unavailable(err)
		}
		ev := dbo4videostreaming.NewEvent(c.ActionBackgroundAdded, userID, now)
		ev.BackgroundID = bgID
		if err := f.insertEvent(ctx, tx, ref, ev); err != nil {
			return err
		}
		opt = f.backgroundOption(bgID, bg)
		return nil
	})
	if err != nil {
		f.unlinkMedia(ctx, userID, target)
		return dto4videostreaming.BackgroundOption{}, err
	}
	return opt, nil
}

// unlinkMedia releases a background's media link; a failure is logged (by
// fixed message) and leaves the asset referenced, never a broken background.
func (f *Facade) unlinkMedia(ctx context.Context, userID string, target MediaTarget) {
	if err := f.o.Media.Unlink(ctx, userID, target, c.MediaRole); err != nil {
		f.o.Logger.WarnContext(ctx, "videostreaming: media unlink failed", "target", target.ID)
	}
}

// DeleteBackground deletes a custom background and releases its media link
// (the media module's 30-day orphan grace then purges the blob). If it was
// the channel default, the same transaction resets the default to the
// sunrise-soft preset; shows that picked it fall back at go-live.
func (f *Facade) DeleteBackground(ctx context.Context, userID string, req dto4videostreaming.BackgroundRequest) error {
	if err := validUser(userID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	if f.o.Media == nil {
		return unavailable(errNoMedia)
	}
	ref := youtubeRef(req.ChannelID)
	var found bool
	err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		found = false
		now := f.now()
		chRec, ch, err := ownedChannel(ctx, tx, userID, ref)
		if err != nil {
			return err
		}
		rec, _ := d.NewBackgroundRecord(ref, req.BackgroundID)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return nil
			}
			return unavailable(err)
		}
		found = true
		if err := tx.Delete(ctx, rec.Key()); err != nil {
			return unavailable(err)
		}
		if ch.DefaultBackground.BackgroundID == req.BackgroundID {
			ch.DefaultBackground = dto4videostreaming.BackgroundChoice{Preset: c.DefaultPresetID}
			touch(ch, userID, now)
			if err := tx.Set(ctx, chRec); err != nil {
				return unavailable(err)
			}
		}
		ev := dbo4videostreaming.NewEvent(c.ActionBackgroundDeleted, userID, now)
		ev.BackgroundID = req.BackgroundID
		return f.insertEvent(ctx, tx, ref, ev)
	})
	if err == nil && found {
		f.unlinkMedia(ctx, userID, mediaTarget(ref, req.BackgroundID))
	}
	return err
}

// SetDefaults changes the channel's default background and/or "vertical by
// default" (which needs a portrait destination).
func (f *Facade) SetDefaults(ctx context.Context, userID string, req dto4videostreaming.SetDefaultsRequest) error {
	if err := validUser(userID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	ref := youtubeRef(req.ChannelID)
	return f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		chRec, ch, err := ownedChannel(ctx, tx, userID, ref)
		if err != nil {
			return err
		}
		ev := dbo4videostreaming.NewEvent(c.ActionDefaultChanged, userID, now)
		if b := req.Background; b != nil {
			if b.Preset != "" {
				if _, ok := c.PresetByID(b.Preset); !ok {
					return dto4videostreaming.Invalid("unknown preset")
				}
			} else {
				rec, _ := d.NewBackgroundRecord(ref, b.BackgroundID)
				if err := tx.Get(ctx, rec); err != nil {
					if record.IsNotFound(err) {
						return dto4videostreaming.ErrNotFound
					}
					return unavailable(err)
				}
				ev.BackgroundID = b.BackgroundID
			}
			ch.DefaultBackground = *b
		}
		if v := req.VerticalByDefault; v != nil {
			if *v && ch.DefaultDestinationIDs.Portrait == "" {
				return dto4videostreaming.Invalid("add a vertical destination first")
			}
			ch.VerticalByDefault = *v
		}
		touch(ch, userID, now)
		if err := tx.Set(ctx, chRec); err != nil {
			return unavailable(err)
		}
		return f.insertEvent(ctx, tx, ref, ev)
	})
}
