package facade4videostreaming

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"

	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func goLive(ids ...string) dto4videostreaming.ChannelGoLive {
	return dto4videostreaming.ChannelGoLive{UserID: alice, SpaceID: space1, ShowID: "sh_1", Platform: "youtube", ChannelID: chID, DestinationIDs: ids}
}

func TestResolveGoLive(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.linked(chID, space1)
	land := k.saveDest(chID, "landscape", canary)
	land2 := k.saveDest(chID, "landscape", "SECOND-key-0000-0002")
	port := k.saveDest(chID, "portrait", "PORTRAIT-key-0000-0003")

	// no destination named: a bad request, no key opened, no row
	opened := k.sealer.opened
	_, err := k.f.ResolveGoLive(k.ctx, goLive())
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	if k.sealer.opened != opened {
		t.Fatal("a key was opened")
	}
	r, err := k.f.ResolveGoLive(k.ctx, goLive(land.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Landscape) != 1 || r.Landscape[0].Key.Reveal() != canary || r.Landscape[0].URL != ingest || r.Portrait != nil || r.Handle != "@alexlive" ||
		r.Background.Landscape != "https://qnastage.tv/assets/stream-backgrounds/sunrise-soft-landscape.png" {
		t.Fatalf("resolved %v", r)
	}
	if k.sealer.opened != opened+1 {
		t.Fatalf("opened %d keys, want exactly the named one", k.sealer.opened-opened)
	}
	bob := goLive(land.ID, port.ID)
	bob.UserID = "u_bob" // an admin of space1
	r, err = k.f.ResolveGoLive(k.ctx, bob)
	if err != nil || r.Portrait == nil || r.Portrait.Key.Reveal() != "PORTRAIT-key-0000-0003" {
		t.Fatalf("vertical %v %v", r, err)
	}
	// explicit simulcast + vertical with a preset
	req := goLive(land.ID, land2.ID, port.ID)
	req.Background = dto4videostreaming.BackgroundChoice{Preset: "coral-calm"}
	r, err = k.f.ResolveGoLive(k.ctx, req)
	if err != nil || len(r.Landscape) != 2 || r.Portrait == nil || r.Background.Portrait != "https://qnastage.tv/assets/stream-backgrounds/coral-calm-portrait.png" {
		t.Fatalf("simulcast %v %v", r, err)
	}
	// a custom background, then deleted: falls back to the preset
	bg, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
	if err != nil {
		t.Fatal(err)
	}
	req = goLive(land.ID)
	req.Background = dto4videostreaming.BackgroundChoice{BackgroundID: bg.ID}
	r, err = k.f.ResolveGoLive(k.ctx, req)
	if err != nil || r.Background.Landscape != "https://media.sneat.co/m/"+mediaOK+"/stream-landscape" || r.Background.Portrait != "https://media.sneat.co/m/"+mediaOK+"/stream-portrait" {
		t.Fatalf("custom bg %v %v", r, err)
	}
	if err := k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: bg.ID}); err != nil {
		t.Fatal(err)
	}
	r, err = k.f.ResolveGoLive(k.ctx, req)
	if err != nil || r.Background.Landscape != "https://qnastage.tv/assets/stream-backgrounds/sunrise-soft-landscape.png" {
		t.Fatalf("fallback %v %v", r, err)
	}
	// no media library: presets only
	k.f.o.Media = nil
	if r, _ = k.f.ResolveGoLive(k.ctx, req); r.Background.Landscape == "" {
		t.Fatal("no background without media")
	}
	used := 0
	for _, a := range k.events(chID) {
		if a == "key_used" {
			used++
		}
	}
	if used != 1+2+3+1+1+1 {
		t.Fatalf("key_used rows %d", used)
	}
	v := k.channel(chID)
	if v.Destinations[0].LastUsedAt == nil {
		t.Fatal("lastUsedAt not set")
	}
}

func TestResolveGoLiveRefusals(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	land := k.saveDest(chID, "landscape", canary)
	port := k.saveDest(chID, "portrait", "PORTRAIT-key-0000-0003")

	_, err := k.f.ResolveGoLive(k.ctx, goLive(land.ID))
	isCode(t, err, dto4videostreaming.ErrChannelNotLinked)
	k.linked(chID, space1)

	for name, c := range map[string]struct {
		mut  func(*dto4videostreaming.ChannelGoLive)
		want *dto4videostreaming.Error
	}{
		"user":      {func(r *dto4videostreaming.ChannelGoLive) { r.UserID = "" }, dto4videostreaming.ErrUnauthorized},
		"space":     {func(r *dto4videostreaming.ChannelGoLive) { r.SpaceID = "" }, dto4videostreaming.ErrBadRequest},
		"show":      {func(r *dto4videostreaming.ChannelGoLive) { r.ShowID = "a/b" }, dto4videostreaming.ErrBadRequest},
		"platform":  {func(r *dto4videostreaming.ChannelGoLive) { r.Platform = "twitch" }, dto4videostreaming.ErrChannelNotFound},
		"channelID": {func(r *dto4videostreaming.ChannelGoLive) { r.ChannelID = "x" }, dto4videostreaming.ErrChannelNotFound},
		"too many":  {func(r *dto4videostreaming.ChannelGoLive) { r.DestinationIDs = []string{"a1", "a2", "a3", "a4"} }, dto4videostreaming.ErrBadRequest},
		"bad id":    {func(r *dto4videostreaming.ChannelGoLive) { r.DestinationIDs = []string{"x"} }, dto4videostreaming.ErrBadRequest},
		"duplicate": {func(r *dto4videostreaming.ChannelGoLive) { r.DestinationIDs = []string{land.ID, land.ID} }, dto4videostreaming.ErrBadRequest},
		"bad bg":    {func(r *dto4videostreaming.ChannelGoLive) { r.Background.BackgroundID = "x" }, dto4videostreaming.ErrBadRequest},
		"both bg": {func(r *dto4videostreaming.ChannelGoLive) {
			r.Background = dto4videostreaming.BackgroundChoice{Preset: "a", BackgroundID: "bg_abcdef"}
		}, dto4videostreaming.ErrBadRequest},
		"moderator":     {func(r *dto4videostreaming.ChannelGoLive) { r.UserID = "u_mod" }, dto4videostreaming.ErrForbidden},
		"not found":     {func(r *dto4videostreaming.ChannelGoLive) { r.ChannelID = chID2 }, dto4videostreaming.ErrChannelNotFound},
		"other space":   {func(r *dto4videostreaming.ChannelGoLive) { r.SpaceID = space2 }, dto4videostreaming.ErrChannelNotLinked},
		"unknown id":    {func(r *dto4videostreaming.ChannelGoLive) { r.DestinationIDs = []string{"zzzzzz"} }, dto4videostreaming.ErrStreamKeyUnreadable},
		"portrait only": {func(r *dto4videostreaming.ChannelGoLive) { r.DestinationIDs = []string{port.ID} }, dto4videostreaming.ErrBadRequest},
	} {
		req := goLive(land.ID)
		c.mut(&req)
		if _, err := k.f.ResolveGoLive(k.ctx, req); err == nil || !isErr(err, c.want) {
			t.Errorf("%s: %v, want %s", name, err, c.want.Code)
		}
	}
	// no defaults left
	if err := k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: land.ID}); err != nil {
		t.Fatal(err)
	}
	_, err = k.f.ResolveGoLive(k.ctx, goLive())
	isCode(t, err, dto4videostreaming.ErrBadRequest)

	// roles port failing / missing, sealer missing
	k.roles.err = errBoom
	_, err = k.f.ResolveGoLive(k.ctx, goLive(port.ID))
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	k.roles.err = nil
	k.f.o.SpaceRoles = nil
	_, err = k.f.ResolveGoLive(k.ctx, goLive(port.ID))
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	k.f.o.SpaceRoles = k.roles
	k.f.o.Sealer = nil
	_, err = k.f.ResolveGoLive(k.ctx, goLive(port.ID))
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func isErr(err error, want *dto4videostreaming.Error) bool {
	return dto4videostreaming.CodeOf(err) == want
}

func TestResolveGoLiveOpenFailedIsAudited(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.linked(chID, space1)
	land := k.saveDest(chID, "landscape", canary)
	k.sealer.failOpen = true
	_, err := k.f.ResolveGoLive(k.ctx, goLive(land.ID))
	isCode(t, err, dto4videostreaming.ErrStreamKeyUnreadable)
	found := false
	for _, a := range k.events(chID) {
		found = found || a == "key_open_failed"
	}
	if !found {
		t.Fatal("key_open_failed not written in the same transaction")
	}
}

func TestResolveGoLiveFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.linked(chID, space1)
		land := k.saveDest(chID, "landscape", canary)
		bg, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
		if err != nil {
			t.Fatal(err)
		}
		return func() error {
			req := goLive(land.ID)
			req.Background.BackgroundID = bg.ID
			_, err := k.f.ResolveGoLive(k.ctx, req)
			return err
		}
	})
	sweep(t, "insert", func(k *kit) func() error {
		k.verified(chID)
		k.linked(chID, space1)
		land := k.saveDest(chID, "landscape", canary)
		k.sealer.failOpen = true
		return func() error {
			_, err := k.f.ResolveGoLive(k.ctx, goLive(land.ID))
			return err
		}
	})
}

func TestResolveBackground(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	rb := func(user, space, platform, ch string, choice dto4videostreaming.BackgroundChoice) (dto4videostreaming.StreamBackgroundURLs, error) {
		return k.f.ResolveBackground(k.ctx, user, space, platform, ch, choice)
	}
	_, err := rb(alice, space1, "youtube", chID, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrChannelNotLinked)
	k.linked(chID, space1)
	k.saveDest(chID, "landscape", canary)
	opened := k.sealer.opened
	before := len(k.events(chID))
	urls, err := rb(alice, space1, "youtube", chID, dto4videostreaming.BackgroundChoice{})
	if err != nil || urls.Portrait != "https://qnastage.tv/assets/stream-backgrounds/sunrise-soft-portrait.png" {
		t.Fatalf("%v %v", urls, err)
	}
	bg, _ := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
	urls, err = rb("u_bob", space1, "youtube", chID, dto4videostreaming.BackgroundChoice{BackgroundID: bg.ID})
	if err != nil || urls.Landscape != "https://media.sneat.co/m/"+mediaOK+"/stream-landscape" {
		t.Fatalf("%v %v", urls, err)
	}
	if k.sealer.opened != opened || len(k.events(chID)) != before+1 { // +1 = background_added
		t.Fatal("ResolveBackground opened a key or wrote a row")
	}
	_, err = rb("u_mod", space1, "youtube", chID, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrForbidden)
	_, err = rb(alice, space1, "twitch", chID, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	_, err = rb(alice, space1, "youtube", chID2, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	_, err = rb("", space1, "youtube", chID, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	_, err = rb(alice, "", "youtube", chID, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	k.f.db = func(context.Context) (dal.DB, error) { return nil, errBoom }
	_, err = rb(alice, space1, "youtube", chID, dto4videostreaming.BackgroundChoice{})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	// a custom preset base
	f := New(nil, Options{PresetBaseURL: "https://cdn.example/bg/"})
	if f.presetURLs("nope").Landscape != "https://cdn.example/bg/sunrise-soft-landscape.png" {
		t.Fatal("preset base")
	}
}
