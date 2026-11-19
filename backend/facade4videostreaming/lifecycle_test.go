package facade4videostreaming

import (
	"testing"

	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func TestDeleteChannel(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.linked(chID, space1)
	k.linked(chID, space2)
	k.saveDest(chID, "landscape", canary)
	if _, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK}); err != nil {
		t.Fatal(err)
	}
	req := dto4videostreaming.ChannelRequest{ChannelID: chID}
	isCode(t, k.f.DeleteChannel(k.ctx, "", req), dto4videostreaming.ErrUnauthorized)
	isCode(t, k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{}), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.DeleteChannel(k.ctx, bob, req), dto4videostreaming.ErrForbidden)
	if err := k.f.DeleteChannel(k.ctx, alice, req); err != nil {
		t.Fatal(err)
	}
	_, err := k.f.GetChannel(k.ctx, alice, req)
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	if got := k.events(chID); len(got) != 0 {
		t.Fatalf("events left %v", got)
	}
	if len(k.media.unlinked) != 1 || len(k.links.unlinked) != 1 || k.links.unlinked[0] != space1+","+space2+"|"+chID {
		t.Fatalf("unlinks media %v spaces %v", k.media.unlinked, k.links.unlinked)
	}
	_, err = k.f.ResolveGoLive(k.ctx, goLive())
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
}

func TestDeleteChannelManyEvents(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.f.o.SpaceLinks, k.f.o.Media = nil, nil
	for i := 0; i < eventsBatch; i++ { // + verified = 401 rows: two batches
		on := i%2 == 0
		_ = on
		if err := k.f.SetDefaults(k.ctx, alice, dto4videostreaming.SetDefaultsRequest{ChannelID: chID, Background: &dto4videostreaming.BackgroundChoice{Preset: "sand-dune"}}); err != nil {
			t.Fatal(err)
		}
	}
	k.links.err = errBoom // not bound: never called
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
	if got := k.events(chID); len(got) != 0 {
		t.Fatalf("%d events left", len(got))
	}
}

func TestDeleteChannelFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.linked(chID, space1)
		k.saveDest(chID, "landscape", canary)
		if _, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK}); err != nil {
			t.Fatal(err)
		}
		return func() error {
			return k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
		}
	})
	k := newKit(t)
	k.verified(chID)
	k.linked(chID, space1)
	k.links.err = errBoom
	isCode(t, k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}), dto4videostreaming.ErrUnavailable)
}

func TestDeleteUserData(t *testing.T) {
	k := newKit(t)
	k.verified(chID) // alice alone: deleted
	k.verified(chID2)
	if err := k.f.AddOwner(k.ctx, alice, dto4videostreaming.OwnerRequest{ChannelID: chID2, UserID: bob}); err != nil {
		t.Fatal(err)
	}
	// a pending channel claimed by alice alone, and one shared with bob
	k.yt.ch["UCpppppppppppppppppppppp"] = YouTubeChannel{ID: "UCpppppppppppppppppppppp", Title: "P"}
	k.yt.ch["UCqqqqqqqqqqqqqqqqqqqqqq"] = YouTubeChannel{ID: "UCqqqqqqqqqqqqqqqqqqqqqq", Title: "Q"}
	for _, c := range []struct{ user, ch string }{{alice, "UCpppppppppppppppppppppp"}, {alice, "UCqqqqqqqqqqqqqqqqqqqqqq"}, {bob, "UCqqqqqqqqqqqqqqqqqqqqqq"}} {
		if _, err := k.f.ClaimChannel(k.ctx, c.user, dto4videostreaming.ClaimChannelRequest{Channel: c.ch}); err != nil {
			t.Fatal(err)
		}
	}
	isCode(t, k.f.DeleteUserData(k.ctx, ""), dto4videostreaming.ErrUnauthorized)
	if err := k.f.DeleteUserData(k.ctx, alice); err != nil {
		t.Fatal(err)
	}
	if mine, _ := k.f.ListMyChannels(k.ctx, alice); len(mine) != 0 {
		t.Fatalf("alice still has %+v", mine)
	}
	bobs, _ := k.f.ListMyChannels(k.ctx, bob)
	if len(bobs) != 2 || bobs[0].ChannelID != chID2 || bobs[1].Claim == nil {
		t.Fatalf("bob %+v", bobs)
	}
	if v, _ := k.f.GetChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID2}); len(v.OwnerUserIDs) != 1 || v.OwnerUserIDs[0] != bob {
		t.Fatalf("owners %+v", v.OwnerUserIDs)
	}
	_, err := k.f.GetChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	if err := k.f.DeleteUserData(k.ctx, alice); err != nil {
		t.Fatal(err) // nothing left
	}
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.verified(chID2)
		_ = k.f.AddOwner(k.ctx, alice, dto4videostreaming.OwnerRequest{ChannelID: chID2, UserID: bob})
		k.yt.ch["UCqqqqqqqqqqqqqqqqqqqqqq"] = YouTubeChannel{ID: "UCqqqqqqqqqqqqqqqqqqqqqq", Title: "Q"}
		_, _ = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "UCqqqqqqqqqqqqqqqqqqqqqq"})
		_, _ = k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: "UCqqqqqqqqqqqqqqqqqqqqqq"})
		return func() error { return k.f.DeleteUserData(k.ctx, alice) }
	})
}

// A channel deleted between the query and the transaction is skipped.
func TestLeaveChannelGone(t *testing.T) {
	k := newKit(t)
	if err := k.f.leaveChannel(k.ctx, alice, youtubeRef(chID)); err != nil {
		t.Fatal(err)
	}
}
