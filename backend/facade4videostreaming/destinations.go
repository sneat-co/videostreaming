package facade4videostreaming

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// binding is the SecretBox associated data of one destination's key: an
// envelope copied to another channel, destination or version fails to open.
func binding(ref d.ChannelRef, destinationID string, keyVersion int) SecretBinding {
	return SecretBinding{
		Purpose:    c.SecretPurpose,
		AccountID:  ref.AccountID(destinationID),
		Provider:   ref.Platform,
		KeyVersion: strconv.Itoa(keyVersion),
	}
}

// platformOf derives the platform from the ingest host; the client cannot
// set it.
func platformOf(ingestURL string) string {
	u, _ := url.Parse(ingestURL) // validated before
	host := strings.ToLower(u.Hostname())
	if host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") {
		return c.PlatformYouTube
	}
	return "custom"
}

func keyLast4(key string) string {
	if len(key) < c.StreamKeyLast4From {
		return ""
	}
	return key[len(key)-4:]
}

// removeDefault drops a destination from the channel defaults; losing the
// portrait default also turns verticalByDefault off.
func removeDefault(ch *dbo4videostreaming.ChannelDbo, destinationID string) {
	ch.DefaultDestinationIDs.Landscape = slices.DeleteFunc(slices.Clone(ch.DefaultDestinationIDs.Landscape), func(id string) bool { return id == destinationID })
	if len(ch.DefaultDestinationIDs.Landscape) == 0 {
		ch.DefaultDestinationIDs.Landscape = nil
	}
	if ch.DefaultDestinationIDs.Portrait == destinationID {
		ch.DefaultDestinationIDs.Portrait = ""
		ch.VerticalByDefault = false
	}
}

// addDefault makes the first landscape and the first portrait destination
// the channel defaults.
func addDefault(ch *dbo4videostreaming.ChannelDbo, destinationID, orientation string) {
	switch {
	case orientation == c.OrientationLandscape && len(ch.DefaultDestinationIDs.Landscape) == 0:
		ch.DefaultDestinationIDs.Landscape = []string{destinationID}
	case orientation == c.OrientationPortrait && ch.DefaultDestinationIDs.Portrait == "":
		ch.DefaultDestinationIDs.Portrait = destinationID
	}
}

// SaveDestination saves a new destination (at most 6 per channel) or
// replaces the key of one (keyVersion+1, new nonce and envelope, old
// ciphertext overwritten). The key is sealed through SecretSealer; the
// answer never carries it. The caller must own the channel.
func (f *Facade) SaveDestination(ctx context.Context, userID string, req dto4videostreaming.SaveDestinationRequest) (dto4videostreaming.DestinationView, error) {
	var view dto4videostreaming.DestinationView
	if err := validUser(userID); err != nil {
		return view, err
	}
	if err := req.Validate(); err != nil {
		return view, err
	}
	if f.o.Sealer == nil {
		return view, unavailableBy(dto4videostreaming.CauseNotBound, errNoSealer)
	}
	ref := youtubeRef(req.ChannelID)
	replace := req.DestinationID != ""
	err := f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		chRec, ch, err := ownedChannel(ctx, tx, userID, ref)
		if err != nil {
			return err
		}
		destID := req.DestinationID
		if !replace {
			if destID, err = freshID(ctx, tx, f.newDestinationID, func(id string) *record.Key { return d.NewDestinationKey(ref, id) }); err != nil {
				return err
			}
		}
		destRec, dest := d.NewDestinationRecord(ref, destID)
		action := c.ActionKeySaved
		if replace {
			if err := tx.Get(ctx, destRec); err != nil {
				if record.IsNotFound(err) {
					return dto4videostreaming.ErrNotFound
				}
				return unavailable(err)
			}
			action = c.ActionKeyReplaced
			if dest.Orientation != req.Orientation {
				removeDefault(ch, destID)
			}
		} else {
			keys, err := queryAll(ctx, tx, d.SelectKeys(d.NewDestinationsRef(ref)))
			if err != nil {
				return err
			}
			if len(keys) >= c.MaxDestinations {
				return dto4videostreaming.ErrLimitReached
			}
			*dest = dbo4videostreaming.DestinationDbo{CreatedAt: now, CreatedByUserID: userID, Source: c.SourcePasted}
		}
		dest.KeyVersion++
		plaintext := []byte(req.Key.Reveal())
		envelope, err := f.o.Sealer.Seal(binding(ref, destID, dest.KeyVersion), plaintext)
		clear(plaintext)
		if err != nil {
			return unavailableBy(dto4videostreaming.CauseSealer, err)
		}
		dest.KeyEnvelope = dbo4videostreaming.KeyEnvelope(envelope)
		dest.Platform = platformOf(req.IngestURL)
		dest.Orientation = req.Orientation
		dest.Label = strings.TrimSpace(req.Label)
		dest.IngestURL = req.IngestURL
		dest.KeyLast4 = keyLast4(req.Key.Reveal())
		dest.UpdatedAt, dest.UpdatedByUserID = now, userID
		addDefault(ch, destID, dest.Orientation)
		touch(ch, userID, now)
		if err := tx.Set(ctx, chRec); err != nil {
			return unavailable(err)
		}
		if err := tx.Set(ctx, destRec); err != nil {
			return unavailable(err)
		}
		ev := dbo4videostreaming.NewEvent(action, userID, now)
		ev.DestinationID, ev.KeyLast4, ev.KeyVersion = destID, dest.KeyLast4, dest.KeyVersion
		if err := f.insertEvent(ctx, tx, ref, ev); err != nil {
			return err
		}
		view = destinationView(destID, dest)
		return nil
	})
	return view, err
}

// ForgetDestination deletes a destination and its ciphertext at once; the
// key_forgotten row keeps only keyLast4. Forgetting a destination that is
// already gone succeeds and writes nothing.
func (f *Facade) ForgetDestination(ctx context.Context, userID string, req dto4videostreaming.DestinationRequest) error {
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
		destRec, dest := d.NewDestinationRecord(ref, req.DestinationID)
		if err := tx.Get(ctx, destRec); err != nil {
			if record.IsNotFound(err) {
				return nil
			}
			return unavailable(err)
		}
		removeDefault(ch, req.DestinationID)
		touch(ch, userID, now)
		if err := tx.Delete(ctx, destRec.Key()); err != nil {
			return unavailable(err)
		}
		if err := tx.Set(ctx, chRec); err != nil {
			return unavailable(err)
		}
		ev := dbo4videostreaming.NewEvent(c.ActionKeyForgotten, userID, now)
		ev.DestinationID, ev.KeyLast4, ev.KeyVersion = req.DestinationID, dest.KeyLast4, dest.KeyVersion
		return f.insertEvent(ctx, tx, ref, ev)
	})
}
