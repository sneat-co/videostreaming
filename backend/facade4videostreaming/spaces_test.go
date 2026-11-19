package facade4videostreaming

import (
	"context"
	"fmt"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func link(id, space string) dto4videostreaming.SpaceLinkRequest {
	return dto4videostreaming.SpaceLinkRequest{ChannelID: id, SpaceID: space}
}

func TestLinkListUnlinkSpace(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.verified(chID2)
	k.linked(chID, space1)
	k.linked(chID, space1) // idempotent
	k.linked(chID2, space1)
	k.linked(chID, space2) // alice is admin there
	k.saveDest(chID, "landscape", canary)
	if _, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK}); err != nil {
		t.Fatal(err)
	}
	if len(k.links.linked) != 3 {
		t.Fatalf("space-side links %v", k.links.linked)
	}
	list, err := k.f.ListSpaceChannels(k.ctx, bob, space1) // bob: admin of space1, owns nothing
	if err != nil || len(list) != 2 || list[0].ChannelID != chID || list[1].Title != "Brand" {
		t.Fatalf("list %+v %v", list, err)
	}
	c := list[0]
	if len(c.Destinations) != 1 || c.Destinations[0].KeyLast4 != "x7Qa" || len(c.Backgrounds) != 1 || len(c.Presets) != 8 || c.Default.Preset != "sunrise-soft" {
		t.Fatalf("stream channel %+v", c)
	}
	if v := k.channel(chID); len(v.Spaces) != 2 || v.Spaces[0].SpaceID != space1 {
		t.Fatalf("spaces %+v", v.Spaces)
	}
	// bob owns space1? no, admin: may not unlink someone else's channel
	isCode(t, k.f.UnlinkSpace(k.ctx, bob, link(chID, space1)), dto4videostreaming.ErrForbidden)
	// the Space's owner may (carol owns space1)
	k.roles.m["u_carol|"+space1] = []string{"owner"}
	if err := k.f.UnlinkSpace(k.ctx, "u_carol", link(chID2, space1)); err != nil {
		t.Fatal(err)
	}
	if err := k.f.UnlinkSpace(k.ctx, alice, link(chID, space1)); err != nil {
		t.Fatal(err)
	}
	if err := k.f.UnlinkSpace(k.ctx, alice, link(chID, space1)); err != nil {
		t.Fatal(err) // not linked any more
	}
	if list, _ := k.f.ListSpaceChannels(k.ctx, alice, space1); len(list) != 0 {
		t.Fatalf("still listed %+v", list)
	}
	if len(k.links.unlinked) != 2 {
		t.Fatalf("space-side unlinks %v", k.links.unlinked)
	}
}

func TestLinkSpaceRefusals(t *testing.T) {
	k := newKit(t)
	isCode(t, k.f.LinkSpace(k.ctx, "", link(chID, space1)), dto4videostreaming.ErrUnauthorized)
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, "")), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.LinkSpace(k.ctx, alice, link("x", space1)), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, "sp_other")), dto4videostreaming.ErrForbidden)
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrChannelNotFound)
	k.verified(chID)
	isCode(t, k.f.LinkSpace(k.ctx, bob, link(chID, space1)), dto4videostreaming.ErrForbidden) // admin, not channel owner
	k.links.err = errBoom
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrUnavailable)
	k.links.err = nil
	k.f.o.SpaceLinks = nil // mandatory port
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrUnavailable)
	isCode(t, k.f.UnlinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrUnavailable)
	k.f.o.SpaceLinks = k.links
	for i := 0; i < 20; i++ {
		s := fmt.Sprintf("sp_%02d", i)
		k.roles.m[alice+"|"+s] = []string{"owner"}
		k.linked(chID, s)
	}
	k.roles.m[alice+"|sp_20"] = []string{"owner"}
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, "sp_20")), dto4videostreaming.ErrLimitReached)
	k.roles.err = errBoom
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrUnavailable)
	// unlink by a channel owner works without roles
	if err := k.f.UnlinkSpace(k.ctx, alice, link(chID, "sp_00")); err != nil {
		t.Fatal(err)
	}
	isCode(t, k.f.UnlinkSpace(k.ctx, bob, link(chID, "sp_01")), dto4videostreaming.ErrUnavailable)
}

func TestUnlinkSpaceRefusals(t *testing.T) {
	k := newKit(t)
	isCode(t, k.f.UnlinkSpace(k.ctx, "", link(chID, space1)), dto4videostreaming.ErrUnauthorized)
	isCode(t, k.f.UnlinkSpace(k.ctx, alice, link(chID, "")), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.UnlinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrChannelNotFound)
	k.verified(chID)
	k.linked(chID, space1)
	k.links.err = errBoom
	isCode(t, k.f.UnlinkSpace(k.ctx, alice, link(chID, space1)), dto4videostreaming.ErrUnavailable)
}

func TestListSpaceChannelsRefusals(t *testing.T) {
	k := newKit(t)
	_, err := k.f.ListSpaceChannels(k.ctx, "", space1)
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	_, err = k.f.ListSpaceChannels(k.ctx, alice, "")
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.ListSpaceChannels(k.ctx, "u_x", space1)
	isCode(t, err, dto4videostreaming.ErrForbidden)
	k.roles.err = errBoom
	_, err = k.f.ListSpaceChannels(k.ctx, alice, space1)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func TestSpaceFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.saveDest(chID, "landscape", canary)
		return func() error {
			if err := k.f.LinkSpace(k.ctx, alice, link(chID, space1)); err != nil {
				return err
			}
			if _, err := k.f.ListSpaceChannels(k.ctx, alice, space1); err != nil {
				return err
			}
			return k.f.UnlinkSpace(k.ctx, alice, link(chID, space1))
		}
	})
}

func TestSpaceDataCleanup(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.verified(chID2)
	k.linked(chID, space1)
	k.linked(chID2, space1)
	k.linked(chID2, space2)
	if err := k.f.UnlinkDeletedSpace(k.ctx, space1, alice); err != nil {
		t.Fatal(err)
	}
	if v := k.channel(chID2); len(v.Spaces) != 1 || v.Spaces[0].SpaceID != space2 {
		t.Fatalf("spaces %+v", v.Spaces)
	}
	if v := k.channel(chID); len(v.Spaces) != 0 {
		t.Fatalf("spaces %+v", v.Spaces)
	}
	if len(k.links.unlinked) != 0 {
		t.Fatal("the Space-side copy goes with the Space")
	}
	// the participant shape: reads in Prepare, writes in Delete
	err := k.db.RunReadwriteTransaction(k.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		cleanup, err := k.f.PrepareSpaceDataCleanup(ctx, tx, space2, alice)
		if err != nil {
			return err
		}
		if !cleanup.IsEmpty() || cleanup.Channels() != 1 {
			t.Fatalf("cleanup %+v", cleanup)
		}
		return cleanup.DeleteSpaceData(ctx, tx)
	})
	if err != nil {
		t.Fatal(err)
	}
	isCode(t, k.f.UnlinkDeletedSpace(k.ctx, "", alice), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.UnlinkDeletedSpace(k.ctx, space1, ""), dto4videostreaming.ErrUnauthorized)
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.linked(chID, space1)
		return func() error { return k.f.UnlinkDeletedSpace(k.ctx, space1, alice) }
	})
}

func TestSpaceChannelCap(t *testing.T) {
	k := newKit(t)
	ids := []string{"UCa0000000000000000000a0", "UCa0000000000000000000a1", "UCa0000000000000000000a2", "UCa0000000000000000000a3", "UCa0000000000000000000a4", "UCa0000000000000000000a5"}
	for _, id := range ids {
		k.yt.ch[id] = YouTubeChannel{ID: id, Title: id}
		k.verified(id)
	}
	for _, id := range ids[:5] {
		k.linked(id, space1)
	}
	isCode(t, k.f.LinkSpace(k.ctx, alice, link(ids[5], space1)), dto4videostreaming.ErrLimitReached)
	k.linked(ids[5], space2) // another Space is fine
}

func TestDeleteLinkedChannelNeedsLinks(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.linked(chID, space1)
	k.f.o.SpaceLinks = nil
	isCode(t, k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}), dto4videostreaming.ErrUnavailable)
}
