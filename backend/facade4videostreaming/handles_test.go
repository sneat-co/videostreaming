package facade4videostreaming

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// handleDoc reads a handles document straight from the store ("" = absent).
func (k *kit) handleDoc(lower string) string {
	k.t.Helper()
	_, h, found, err := getHandle(k.ctx, k.db.DB, "youtube", lower)
	if err != nil {
		k.t.Fatal(err)
	}
	if !found {
		return ""
	}
	return h.ChannelID + "|" + h.Handle
}

// putHandle writes a handles document straight to the store.
func (k *kit) putHandle(lower string, h dbo4videostreaming.HandleDbo) {
	k.t.Helper()
	rec, dbo := d.NewHandleRecord("youtube", lower)
	*dbo = h
	if err := k.db.DB.RunReadwriteTransaction(k.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, rec)
	}); err != nil {
		k.t.Fatal(err)
	}
}

func (k *kit) setHandle(id, handle string) {
	c := k.yt.ch[id]
	c.Handle = handle
	k.yt.ch[id] = c
}

func TestHandleIndexClaimVerifyResolve(t *testing.T) {
	k := newKit(t)
	if _, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	if got := k.handleDoc("@alexlive"); got != chID+"|@alexlive" {
		t.Fatalf("after claim %q", got)
	}
	_, err := k.f.ResolveHandle(k.ctx, "youtube", "alexlive")
	isCode(t, err, dto4videostreaming.ErrChannelNotFound) // not verified yet
	k.setHandle(chID, "@AlexLive")
	k.verified(chID)
	k.linked(chID, space1)
	for _, h := range []string{"alexlive", "@ALEXLIVE", "AlexLive"} {
		v, err := k.f.ResolveHandle(k.ctx, "youtube", h)
		if err != nil {
			t.Fatalf("%s: %v", h, err)
		}
		want := dto4videostreaming.HandleView{Platform: "youtube", ChannelID: chID, Handle: "@AlexLive", Title: "Alex Live", SpaceIDs: []string{space1}}
		if v.Platform != want.Platform || v.ChannelID != want.ChannelID || v.Handle != want.Handle || v.Title != want.Title || !slices.Equal(v.SpaceIDs, want.SpaceIDs) {
			t.Fatalf("%s: %+v", h, v)
		}
	}
	if got := k.handleDoc("@alexlive"); got != chID+"|@AlexLive" {
		t.Fatalf("after verify %q", got)
	}
}

func TestResolveHandleNoSpacesIsEmptyList(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	v, err := k.f.ResolveHandle(k.ctx, "youtube", "@alexlive")
	if err != nil || v.SpaceIDs == nil || len(v.SpaceIDs) != 0 {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestHandleIndexChangeAndRemoval(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.setHandle(chID, "@AlexNew")
	if err := k.prove(chID, bob); err != nil {
		t.Fatal(err)
	}
	if k.handleDoc("@alexlive") != "" || k.handleDoc("@alexnew") != chID+"|@AlexNew" {
		t.Fatalf("rename: old %q new %q", k.handleDoc("@alexlive"), k.handleDoc("@alexnew"))
	}
	_, err := k.f.ResolveHandle(k.ctx, "youtube", "alexlive")
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	k.setHandle(chID, "")
	if err := k.prove(chID, "u_carol"); err != nil {
		t.Fatal(err)
	}
	if k.handleDoc("@alexnew") != "" {
		t.Fatal("an empty handle keeps the old document")
	}
}

func TestHandleIndexPendingClaimRename(t *testing.T) {
	k := newKit(t)
	if _, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	k.setHandle(chID, "@renamed")
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	if k.handleDoc("@alexlive") != "" || k.handleDoc("@renamed") != chID+"|@renamed" {
		t.Fatal("a pending claim moves its handle document")
	}
}

func TestHandleIndexCollision(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.setHandle(chID2, "@AlexLive") // YouTube moved the handle to another channel
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID2}); err != nil {
		t.Fatal(err)
	}
	if got := k.handleDoc("@alexlive"); got != chID+"|@alexlive" {
		t.Fatalf("an unverified claim took the handle: %q", got)
	}
	if err := k.prove(chID2, bob); err != nil {
		t.Fatal(err)
	}
	if got := k.handleDoc("@alexlive"); got != chID2+"|@AlexLive" {
		t.Fatalf("the latest verify wins: %q", got)
	}
	v, err := k.f.ResolveHandle(k.ctx, "youtube", "alexlive")
	if err != nil || v.ChannelID != chID2 {
		t.Fatalf("%+v %v", v, err)
	}
	// chID renames: its old handle document names chID2 now and stays.
	k.setHandle(chID, "@alexother")
	if err := k.prove(chID, "u_carol"); err != nil {
		t.Fatal(err)
	}
	if k.handleDoc("@alexlive") != chID2+"|@AlexLive" || k.handleDoc("@alexother") != chID+"|@alexother" {
		t.Fatal("a rename deleted another channel's document")
	}
	// Deleting chID2 keeps nothing pointing at it; deleting chID removes its own.
	if err := k.f.DeleteChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID2}); err != nil {
		t.Fatal(err)
	}
	if k.handleDoc("@alexlive") != "" {
		t.Fatal("delete kept the channel's handle document")
	}
	k.putHandle("@alexother", dbo4videostreaming.HandleDbo{ChannelID: chID2, Handle: "@alexother", UpdatedAt: k.now})
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
	if k.handleDoc("@alexother") != chID2+"|@alexother" {
		t.Fatal("delete removed another channel's handle document")
	}
}

func TestDeleteChannelWithoutHandle(t *testing.T) {
	k := newKit(t)
	k.setHandle(chID, "")
	k.verified(chID)
	if err := k.f.DeleteChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID}); err != nil {
		t.Fatal(err)
	}
}

func TestResolveHandleNotFound(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.putHandle("@stale", dbo4videostreaming.HandleDbo{ChannelID: chID2, Handle: "@stale", UpdatedAt: k.now})    // channel gone (TTL)
	k.putHandle("@renamed", dbo4videostreaming.HandleDbo{ChannelID: chID, Handle: "@renamed", UpdatedAt: k.now}) // channel moved on
	for _, c := range [][2]string{
		{"twitch", "alexlive"}, {"youtube", ""}, {"youtube", "a/b"}, {"youtube", "nobody"},
		{"youtube", "stale"}, {"youtube", "renamed"},
	} {
		_, err := k.f.ResolveHandle(k.ctx, c[0], c[1])
		isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	}
}

func TestResolveHandleUnavailable(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	for n := 1; n <= 2; n++ {
		k.fail("get", n)
		_, err := k.f.ResolveHandle(k.ctx, "youtube", "alexlive")
		isCode(t, err, dto4videostreaming.ErrUnavailable)
	}
	k.fail("", 0)
	f := New(func(context.Context) (dal.DB, error) { return nil, errBoom }, Options{})
	_, err := f.ResolveHandle(k.ctx, "youtube", "alexlive")
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func TestHandleIndexFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.setHandle(chID, "@AlexNew")
		return func() error { return k.prove(chID, bob) }
	})
	sweepAll(t, func(k *kit) func() error {
		if _, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
			k.t.Fatal(err)
		}
		k.setHandle(chID, "@renamed")
		return func() error {
			_, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID})
			return err
		}
	})
}

func TestHandleSyncApplyFaults(t *testing.T) {
	k := newKit(t)
	rec, _ := d.NewHandleRecord("youtube", "@x")
	for _, s := range []handleSync{{del: rec.Key()}, {set: rec}} {
		k.fail(map[bool]string{true: "delete", false: "set"}[s.del != nil], 1)
		err := k.db.RunReadwriteTransaction(k.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return s.apply(ctx, tx)
		})
		if !errors.Is(err, dto4videostreaming.ErrUnavailable) {
			t.Fatalf("%v", err)
		}
	}
}

func TestHandleIndexSkipsAnUnwritableHandle(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	for i, bad := range []string{"@", "@alex/live"} {
		k.setHandle(chID, bad)
		if err := k.prove(chID, []string{bob, "u_dave"}[i]); err != nil {
			t.Fatalf("%q: %v", bad, err)
		}
		if k.handleDoc("@alexlive") != "" {
			t.Fatalf("%q: the old document stays", bad)
		}
		if _, err := k.f.ResolveHandle(k.ctx, "youtube", bad); err == nil {
			t.Fatalf("%q resolves", bad)
		}
		k.setHandle(chID, "@alexlive")
		if err := k.prove(chID, []string{"u_carol", "u_erin"}[i]); err != nil {
			t.Fatal(err)
		}
	}
}
