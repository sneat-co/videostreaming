package facade4videostreaming

import (
	"context"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

type destination struct {
	id  string
	dbo *dbo4videostreaming.DestinationDbo
}

type background struct {
	id  string
	dbo *dbo4videostreaming.BackgroundDbo
}

// readChildren reads a channel's destinations and backgrounds, ordered by
// creation (then ID).
func (f *Facade) readChildren(ctx context.Context, qe dal.QueryExecutor, ref d.ChannelRef) ([]destination, []background, error) {
	destRecs, err := queryAll(ctx, qe, d.SelectChildren[dbo4videostreaming.DestinationDbo](d.NewDestinationsRef(ref)))
	if err != nil {
		return nil, nil, err
	}
	bgRecs, err := queryAll(ctx, qe, d.SelectChildren[dbo4videostreaming.BackgroundDbo](d.NewBackgroundsRef(ref)))
	if err != nil {
		return nil, nil, err
	}
	dests := make([]destination, 0, len(destRecs))
	for _, r := range destRecs {
		dests = append(dests, destination{id: r.Key().ID.(string), dbo: r.Data().(*dbo4videostreaming.DestinationDbo)})
	}
	slices.SortFunc(dests, func(a, b destination) int {
		if n := a.dbo.CreatedAt.Compare(b.dbo.CreatedAt); n != 0 {
			return n
		}
		return strings.Compare(a.id, b.id)
	})
	bgs := make([]background, 0, len(bgRecs))
	for _, r := range bgRecs {
		bgs = append(bgs, background{id: r.Key().ID.(string), dbo: r.Data().(*dbo4videostreaming.BackgroundDbo)})
	}
	slices.SortFunc(bgs, func(a, b background) int {
		if n := a.dbo.CreatedAt.Compare(b.dbo.CreatedAt); n != 0 {
			return n
		}
		return strings.Compare(a.id, b.id)
	})
	return dests, bgs, nil
}

// destinationView is the write-only view: never the envelope.
func destinationView(id string, dest *dbo4videostreaming.DestinationDbo) dto4videostreaming.DestinationView {
	return dto4videostreaming.DestinationView{
		ID: id, Platform: dest.Platform, Orientation: dest.Orientation, Label: dest.Label,
		IngestURL: dest.IngestURL, KeyLast4: dest.KeyLast4, KeyVersion: dest.KeyVersion,
		UpdatedAt: dest.UpdatedAt, UpdatedByUserID: dest.UpdatedByUserID, LastUsedAt: dest.LastUsedAt,
	}
}

func savedDestination(id string, dest *dbo4videostreaming.DestinationDbo) dto4videostreaming.SavedDestination {
	return dto4videostreaming.SavedDestination{ID: id, Orientation: dest.Orientation, Label: dest.Label, KeyLast4: dest.KeyLast4, Platform: dest.Platform}
}

// backgroundOption builds a custom background's two variant URLs.
func (f *Facade) backgroundOption(id string, bg *dbo4videostreaming.BackgroundDbo) dto4videostreaming.BackgroundOption {
	opt := dto4videostreaming.BackgroundOption{ID: id, Title: bg.Title}
	if f.o.Media != nil {
		opt.LandscapeURL = f.o.Media.VariantURL(bg.MediaID, c.VariantLandscape)
		opt.PortraitURL = f.o.Media.VariantURL(bg.MediaID, c.VariantPortrait)
		opt.ThumbURL = f.o.Media.VariantURL(bg.MediaID, c.VariantThumbnail)
	}
	return opt
}

func (f *Facade) backgroundOptions(_ d.ChannelRef, bgs []background) []dto4videostreaming.BackgroundOption {
	out := make([]dto4videostreaming.BackgroundOption, 0, len(bgs))
	for _, bg := range bgs {
		out = append(out, f.backgroundOption(bg.id, bg.dbo))
	}
	return out
}

func presetOption(p c.Preset) dto4videostreaming.BackgroundOption {
	return dto4videostreaming.BackgroundOption{ID: p.ID, Title: p.Title, LandscapeURL: p.LandscapeURL, PortraitURL: p.PortraitURL, ThumbURL: p.ThumbURL, Preset: true}
}

func (f *Facade) presetOptions() []dto4videostreaming.BackgroundOption {
	presets := c.PresetsAt(f.o.PresetBaseURL)
	out := make([]dto4videostreaming.BackgroundOption, 0, len(presets))
	for _, p := range presets {
		out = append(out, presetOption(p))
	}
	return out
}

// Presets lists the 8 built-in backgrounds.
func (f *Facade) Presets() []dto4videostreaming.BackgroundOption { return f.presetOptions() }
