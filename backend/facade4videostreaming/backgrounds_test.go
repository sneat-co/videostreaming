package facade4videostreaming

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func TestBackgrounds(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	focus := &dto4videostreaming.Focus{X: 0.5, Y: 0.45}
	bg, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK, Title: " Studio wall ", Focus: focus})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(bg.ID, "bg_") || bg.Title != "Studio wall" || bg.LandscapeURL != "https://media.sneat.co/m/"+mediaOK+"/stream-landscape" ||
		bg.ThumbURL != "https://media.sneat.co/m/"+mediaOK+"/thumbnail" {
		t.Fatalf("bg %+v", bg)
	}
	want := "root|videostreaming.channelBackground|youtube/" + chID + "/" + bg.ID + "|background|videostreaming-youtube/" + chID + "/" + bg.ID
	if len(k.media.linkedTo) != 1 || k.media.linkedTo[0] != want {
		t.Fatalf("link %v", k.media.linkedTo)
	}
	if err := k.f.SetDefaults(k.ctx, alice, dto4videostreaming.SetDefaultsRequest{ChannelID: chID, Background: &dto4videostreaming.BackgroundChoice{BackgroundID: bg.ID}}); err != nil {
		t.Fatal(err)
	}
	if v := k.channel(chID); v.Default.BackgroundID != bg.ID || len(v.Backgrounds) != 1 || v.Backgrounds[0].Title != "Studio wall" {
		t.Fatalf("view %+v", v)
	}
	if err := k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: bg.ID}); err != nil {
		t.Fatal(err)
	}
	if v := k.channel(chID); v.Default.Preset != "sunrise-soft" || len(v.Backgrounds) != 0 {
		t.Fatalf("after delete %+v", v)
	}
	// the record is gone before the unlink: the mediaID travels in the call
	if len(k.media.unlinked) != 1 || k.media.unlinked[0] != mediaOK+"|youtube/"+chID+"/"+bg.ID {
		t.Fatalf("unlinked %v", k.media.unlinked)
	}
	// deleting again is a no-op
	if err := k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: bg.ID}); err != nil || len(k.media.unlinked) != 1 {
		t.Fatalf("repeat delete %v %v", err, k.media.unlinked)
	}
	// default title; a non-default delete keeps the channel default
	bg2, _ := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
	if bg2.Title != "Background" {
		t.Fatalf("title %q", bg2.Title)
	}
	if err := k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: bg2.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestBackgroundLimits(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	add := func(a MediaAsset) error {
		a.MediaID = "m_edge"
		k.media.assets["m_edge"] = a
		_, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: "m_edge"})
		return err
	}
	base := MediaAsset{Status: "ready", Access: "public", ContentType: "image/png", Size: 8 << 20, Width: 1920, Height: 1080, CreatedBy: alice}
	edge := func(mut func(*MediaAsset)) MediaAsset { a := base; mut(&a); return a }
	accepted := []MediaAsset{
		base, // exactly 1920x1080 and exactly 8 MB
		edge(func(a *MediaAsset) { a.Width, a.Height = 1080, 1920 }),
		edge(func(a *MediaAsset) { a.Width, a.Height = 4096, 2304 }),
		edge(func(a *MediaAsset) { a.ContentType = "image/jpeg" }),
	}
	for i, a := range accepted {
		if err := add(a); err != nil {
			t.Fatalf("accepted #%d: %v", i, err)
		}
	}
	refused := map[string]MediaAsset{
		"1919x1080": edge(func(a *MediaAsset) { a.Width = 1919 }),
		"1920x1079": edge(func(a *MediaAsset) { a.Height = 1079 }),
		"1080x1919": edge(func(a *MediaAsset) { a.Width, a.Height = 1080, 1919 }),
		"1079x1920": edge(func(a *MediaAsset) { a.Width, a.Height = 1079, 1920 }),
		"4097 long": edge(func(a *MediaAsset) { a.Width, a.Height = 4097, 2304 }),
		"8MB+1":     edge(func(a *MediaAsset) { a.Size = 8<<20 + 1 }),
		"empty":     edge(func(a *MediaAsset) { a.Size = 0 }),
		"webp":      edge(func(a *MediaAsset) { a.ContentType = "image/webp" }),
		"private":   edge(func(a *MediaAsset) { a.Access = "private" }),
		"uploading": edge(func(a *MediaAsset) { a.Status = "uploading" }),
	}
	for name, a := range refused {
		if err := add(a); !isErr(err, dto4videostreaming.ErrBackgroundInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := add(edge(func(a *MediaAsset) { a.CreatedBy = bob })); !isErr(err, dto4videostreaming.ErrForbidden) {
		t.Errorf("someone else's media: %v", err)
	}
	if err := add(base); err != nil {
		t.Fatal(err) // the 5th
	}
	isCode(t, add(base), dto4videostreaming.ErrLimitReached)
	if len(k.media.unlinked) != 1 {
		t.Fatalf("the refused 6th keeps its link: %v", k.media.unlinked)
	}
}

func TestBackgroundErrors(t *testing.T) {
	k := newKit(t)
	ok := dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK}
	_, err := k.f.AddBackground(k.ctx, "", ok)
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	_, err = k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: "bad id"})
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.AddBackground(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	k.verified(chID)
	_, err = k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: "m_unknown"})
	isCode(t, err, dto4videostreaming.ErrBackgroundInvalid)
	k.media.assetErr = errBoom
	_, err = k.f.AddBackground(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	k.media.assetErr, k.media.linkErr = nil, errBoom
	_, err = k.f.AddBackground(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	k.media.linkErr = nil
	k.f.o.Media = nil
	_, err = k.f.AddBackground(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	del := dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: "bg_abcdef"}
	isCode(t, k.f.DeleteBackground(k.ctx, alice, del), dto4videostreaming.ErrUnavailable)
	k.f.o.Media = k.media
	isCode(t, k.f.DeleteBackground(k.ctx, "", del), dto4videostreaming.ErrUnauthorized)
	isCode(t, k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID}), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.DeleteBackground(k.ctx, bob, del), dto4videostreaming.ErrForbidden)

	// an unlink failure is logged by fixed message only
	var logs bytes.Buffer
	k.f.o.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	bg, _ := k.f.AddBackground(k.ctx, alice, ok)
	k.media.unlinkErr = errBoom
	if err := k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: bg.ID}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "media unlink failed") || strings.Contains(logs.String(), "boom") {
		t.Fatalf("logs %q", logs.String())
	}
}

func TestSetDefaults(t *testing.T) {
	k := newKit(t)
	on := true
	set := func(r dto4videostreaming.SetDefaultsRequest) error {
		r.ChannelID = chID
		return k.f.SetDefaults(k.ctx, alice, r)
	}
	isCode(t, k.f.SetDefaults(k.ctx, "", dto4videostreaming.SetDefaultsRequest{}), dto4videostreaming.ErrUnauthorized)
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{}), dto4videostreaming.ErrBadRequest)
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{VerticalByDefault: &on}), dto4videostreaming.ErrChannelNotFound)
	k.verified(chID)
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{VerticalByDefault: &on}), dto4videostreaming.ErrBadRequest)
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{Background: &dto4videostreaming.BackgroundChoice{}}), dto4videostreaming.ErrBadRequest)
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{Background: &dto4videostreaming.BackgroundChoice{Preset: "nope"}}), dto4videostreaming.ErrBadRequest)
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{Background: &dto4videostreaming.BackgroundChoice{BackgroundID: "bg_zzzzzz"}}), dto4videostreaming.ErrNotFound)
	if err := set(dto4videostreaming.SetDefaultsRequest{Background: &dto4videostreaming.BackgroundChoice{Preset: "honey-light"}}); err != nil {
		t.Fatal(err)
	}
	if v := k.channel(chID); v.Default.Preset != "honey-light" {
		t.Fatalf("default %+v", v.Default)
	}
}

func TestBackgroundFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		return func() error {
			bg, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
			if err != nil {
				return err
			}
			if err := k.f.SetDefaults(k.ctx, alice, dto4videostreaming.SetDefaultsRequest{ChannelID: chID, Background: &dto4videostreaming.BackgroundChoice{BackgroundID: bg.ID}}); err != nil {
				return err
			}
			return k.f.DeleteBackground(k.ctx, alice, dto4videostreaming.BackgroundRequest{ChannelID: chID, BackgroundID: bg.ID})
		}
	})
}

func TestSetDefaultDestinations(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	l1 := k.saveDest(chID, "landscape", canary)
	l2 := k.saveDest(chID, "landscape", canary)
	p := k.saveDest(chID, "portrait", canary)
	set := func(r dto4videostreaming.SetDefaultsRequest) error {
		r.ChannelID = chID
		return k.f.SetDefaults(k.ctx, alice, r)
	}
	both := []string{l2.ID, l1.ID}
	if err := set(dto4videostreaming.SetDefaultsRequest{LandscapeDestinationIDs: &both, PortraitDestinationID: &p.ID}); err != nil {
		t.Fatal(err)
	}
	v := k.channel(chID)
	if len(v.DefaultDestinations.Landscape) != 2 || v.DefaultDestinations.Landscape[0] != l2.ID || v.DefaultDestinations.Portrait != p.ID {
		t.Fatalf("%+v", v.DefaultDestinations)
	}
	on := true
	if err := set(dto4videostreaming.SetDefaultsRequest{VerticalByDefault: &on}); err != nil {
		t.Fatal(err)
	}
	none, empty := []string{}, ""
	if err := set(dto4videostreaming.SetDefaultsRequest{LandscapeDestinationIDs: &none, PortraitDestinationID: &empty}); err != nil {
		t.Fatal(err)
	}
	if v = k.channel(chID); len(v.DefaultDestinations.Landscape) != 0 || v.DefaultDestinations.Portrait != "" || v.VerticalByDefault {
		t.Fatalf("cleared %+v %v", v.DefaultDestinations, v.VerticalByDefault)
	}
	wrong := []string{p.ID}
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{LandscapeDestinationIDs: &wrong}), dto4videostreaming.ErrBadRequest)
	missing := "zzzzzz"
	isCode(t, set(dto4videostreaming.SetDefaultsRequest{PortraitDestinationID: &missing}), dto4videostreaming.ErrNotFound)
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		d := k.saveDest(chID, "portrait", canary)
		return func() error {
			return k.f.SetDefaults(k.ctx, alice, dto4videostreaming.SetDefaultsRequest{ChannelID: chID, PortraitDestinationID: &d.ID})
		}
	})
}

func TestBackgroundIDCollisionAndLogs(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.f.o.Random = func(b []byte) { clear(b) }
	if _, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK}); err != nil {
		t.Fatal(err)
	}
	_, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	if len(k.media.linkedTo) != 1 {
		t.Fatal("linked before an ID was found")
	}
}
