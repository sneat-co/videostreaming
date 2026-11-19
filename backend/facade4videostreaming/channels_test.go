package facade4videostreaming

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func TestParseChannelLocator(t *testing.T) {
	for in, want := range map[string]string{
		chID:        chID,
		" " + chID:  chID,
		"@alexlive": "@alexlive",
		"https://www.youtube.com/channel/" + chID:          chID,
		"youtube.com/@alexlive/videos":                     "@alexlive",
		"https://m.youtube.com/@alexlive":                  "@alexlive",
		"http://YouTube.com/channel/" + chID + "/featured": chID,
		"https://www.youtube.com/c/AlexLive":               "@AlexLive",
		"https://www.youtube.com/user/alexlive/videos":     "user:alexlive",
	} {
		got, err := ParseChannelLocator(in)
		if err != nil || got != want {
			t.Errorf("%q -> %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"@", "@a/b", "https://evil.com/@x", "https://youtube.com/watch?v=1", "https://youtube.com/channel/short", "%zz://x", "@" + strings.Repeat("a", 100), "https://youtube.com/user/a,b", "https://youtube.com/c"} {
		if _, err := ParseChannelLocator(in); !errors.Is(err, dto4videostreaming.ErrBadRequest) {
			t.Errorf("%q accepted: %v", in, err)
		}
	}
}

func TestClaimAndVerify(t *testing.T) {
	k := newKit(t)
	claim, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "@alexlive"})
	if err != nil {
		t.Fatal(err)
	}
	if claim.ChannelID != chID || !strings.HasPrefix(claim.Code, "askstage-") || len(claim.Code) != len("askstage-")+6 ||
		!claim.ExpiresAt.Equal(k.now.Add(15*time.Minute)) || claim.Title != "Alex Live" || claim.Handle != "@alexlive" {
		t.Fatalf("claim %+v", claim)
	}
	// a repeat claim shows the same code
	again, _ := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	if again.Code != claim.Code {
		t.Fatal("repeat claim changed the code")
	}
	// bob's pending claim does not block alice
	bobClaim, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	if err != nil || bobClaim.Code == claim.Code {
		t.Fatalf("bob claim %v %v", bobClaim, err)
	}
	mine, _ := k.f.ListMyChannels(k.ctx, alice)
	if len(mine) != 1 || mine[0].Claim == nil || mine[0].Claim.Code != claim.Code || mine[0].Status != "pending" {
		t.Fatalf("my channels %+v", mine)
	}
	// an owner-only read is refused while pending
	_, err = k.f.GetChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrForbidden)

	// verify without the code in the description
	_, err = k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrCodeNotInChannel)
	_, err = k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrTooManyRequests) // within 10 s of the last check
	k.now = k.now.Add(10 * time.Second)
	k.setDescription(chID, "Live AMA every Friday "+claim.Code)
	view, err := k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != "verified" || len(view.OwnerUserIDs) != 1 || view.OwnerUserIDs[0] != alice || view.Default.Preset != "sunrise-soft" || len(view.Presets) != 8 ||
		view.Presets[0].ThumbURL != "https://askstage.tv/assets/stream-backgrounds/sunrise-soft-thumb.webp" {
		t.Fatalf("view %+v", view)
	}
	// the first verifier owns it; an owner's claim is refused
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "https://youtube.com/c/alexlive"})
	isCode(t, err, dto4videostreaming.ErrAlreadyVerified)
	mine, _ = k.f.ListMyChannels(k.ctx, alice)
	if len(mine) != 1 || mine[0].Claim != nil || mine[0].Status != "verified" {
		t.Fatalf("my channels after verify %+v", mine)
	}
	// bob's still-live claim is now a co-owner proof
	if bobs, _ := k.f.ListMyChannels(k.ctx, bob); len(bobs) != 1 || bobs[0].Claim == nil {
		t.Fatalf("bob %+v", bobs)
	}
	k.setDescription(chID, bobClaim.Code)
	view, err = k.f.VerifyChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID})
	if err != nil || len(view.OwnerUserIDs) != 2 || view.OwnerUserIDs[0] != alice {
		t.Fatalf("co-owner %+v %v", view.OwnerUserIDs, err)
	}
	if got := k.events(chID); len(got) != 2 || got[0] != "owner_added" || got[1] != "verified" {
		t.Fatalf("events %v", got)
	}
}

// A valid proof always gets the prover in: at the cap it displaces the
// owner whose proof is oldest, an owner without a proof first.
func TestCoOwnerProofCap(t *testing.T) {
	k := newKit(t)
	k.verified(chID)                                        // alice proves first
	k.forceOwners(chID, "fake1", "fake2", "fake3", "fake4") // e.g. a squatter's IDs, never proved
	k.now = k.now.Add(time.Minute)
	if err := k.prove(chID, bob); err != nil {
		t.Fatal(err)
	}
	v := k.channel(chID)
	if len(v.OwnerUserIDs) != 5 || slices.Contains(v.OwnerUserIDs, "fake1") || !slices.Contains(v.OwnerUserIDs, bob) || v.OwnerUserIDs[0] != alice {
		t.Fatalf("owners %v", v.OwnerUserIDs)
	}
	for _, u := range []string{"u3", "u4", "u5"} {
		k.now = k.now.Add(time.Minute)
		if err := k.prove(chID, u); err != nil {
			t.Fatal(err)
		}
	}
	// all 5 proved: a 6th proof displaces the oldest prover (alice)
	k.now = k.now.Add(time.Minute)
	if err := k.prove(chID, "u6"); err != nil {
		t.Fatal(err)
	}
	v, _ = k.f.GetChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID})
	if len(v.OwnerUserIDs) != 5 || slices.Contains(v.OwnerUserIDs, alice) || !slices.Contains(v.OwnerUserIDs, "u6") {
		t.Fatalf("owners %v", v.OwnerUserIDs)
	}
	_, err := k.f.VerifyChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrAlreadyVerified)
	removed := 0
	for _, a := range k.events(chID) {
		if a == "owner_removed" {
			removed++
		}
	}
	if removed != 5 {
		t.Fatalf("displaced rows %d", removed)
	}
}

// A repeat claim with a live code does not call YouTube.
func TestRepeatClaimSkipsYouTube(t *testing.T) {
	k := newKit(t)
	first, _ := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "@alexlive"})
	k.yt.err = errBoom
	for _, loc := range []string{chID, "@AlexLive", "https://www.youtube.com/@alexlive"} {
		again, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: loc})
		if err != nil || again.Code != first.Code {
			t.Fatalf("%s: %+v %v", loc, again, err)
		}
	}
	// other locators still need YouTube
	for _, loc := range []string{"@other", chID2, "https://youtube.com/user/alex"} {
		_, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: loc})
		isCode(t, err, dto4videostreaming.ErrYouTubeUnavailable)
	}
	k.f.db = func(context.Context) (dal.DB, error) { return nil, errBoom }
	_, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func TestClaimErrors(t *testing.T) {
	k := newKit(t)
	_, err := k.f.ClaimChannel(k.ctx, "", dto4videostreaming.ClaimChannelRequest{Channel: chID})
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{})
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "https://evil.com"})
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "@nobody"})
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	k.yt.err = errBoom
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	isCode(t, err, dto4videostreaming.ErrYouTubeUnavailable)
	k.yt.err = nil
	k.yt.ch["UCbadbadbadbadbadbadbadb"] = YouTubeChannel{ID: chID}
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: "UCbadbadbadbadbadbadbadb"})
	isCode(t, err, dto4videostreaming.ErrYouTubeUnavailable)
	k.f.o.YouTube = nil
	_, err = k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func TestClaimSnippetBounds(t *testing.T) {
	k := newKit(t)
	k.yt.ch[chID] = YouTubeChannel{ID: chID, Title: "  " + strings.Repeat("é", 150), Handle: "alexlive"}
	claim, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	if err != nil || len([]rune(claim.Title)) != 100 || len(claim.Title) != 200 || claim.Handle != "@alexlive" {
		t.Fatalf("%+v %v", claim, err)
	}
	k.yt.ch[chID] = YouTubeChannel{ID: chID, Handle: "@" + strings.Repeat("h", 120)}
	claim, err = k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	if err != nil || claim.Title != chID || claim.Handle != "" {
		t.Fatalf("%+v %v", claim, err)
	}
}

func TestClaimLimitAndExpiry(t *testing.T) {
	k := newKit(t)
	start := k.now
	for i := 0; i < 10; i++ {
		k.now = start.Add(time.Duration(i) * time.Second)
		if _, err := k.f.ClaimChannel(k.ctx, "u"+string(rune('a'+i)), dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
			t.Fatal(err)
		}
	}
	// full, nothing older than 5 minutes: the 11th waits
	_, err := k.f.ClaimChannel(k.ctx, "uk", dto4videostreaming.ClaimChannelRequest{Channel: chID})
	isCode(t, err, dto4videostreaming.ErrLimitReached)
	// a checked claim is never evicted; the oldest unchecked one (ub) is
	k.now = start.Add(5*time.Minute + 10*time.Second)
	_, err = k.f.VerifyChannel(k.ctx, "ua", dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrCodeNotInChannel)
	if _, err := k.f.ClaimChannel(k.ctx, "uk", dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	_, err = k.f.VerifyChannel(k.ctx, "ub", dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrClaimNotFound)
	k.now = k.now.Add(10 * time.Second)
	_, err = k.f.VerifyChannel(k.ctx, "ua", dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrCodeNotInChannel) // still there
	// expired claims fail verification, are not listed and make room
	k.now = start.Add(time.Hour)
	_, err = k.f.VerifyChannel(k.ctx, "uc", dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrClaimExpired)
	if mine, _ := k.f.ListMyChannels(k.ctx, "uc"); len(mine) != 0 {
		t.Fatalf("expired claim listed %+v", mine)
	}
	if _, err := k.f.ClaimChannel(k.ctx, "ul", dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
}

// One user holds at most 3 live claims across channels.
func TestClaimsPerUserCap(t *testing.T) {
	k := newKit(t)
	ids := []string{"UCb0000000000000000000b0", "UCb0000000000000000000b1", "UCb0000000000000000000b2", "UCb0000000000000000000b3"}
	for _, id := range ids {
		k.yt.ch[id] = YouTubeChannel{ID: id, Title: id}
	}
	for _, id := range ids[:3] {
		if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: id}); err != nil {
			t.Fatal(err)
		}
	}
	k.yt.err = errBoom // refused before any YouTube call
	_, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: ids[3]})
	isCode(t, err, dto4videostreaming.ErrLimitReached)
	k.yt.err = nil
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: "@x" + ids[0][2:]}); err == nil {
		t.Fatal("unknown handle claimed")
	}
	k.now = k.now.Add(16 * time.Minute) // all expired: room again
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: ids[3]}); err != nil {
		t.Fatal(err)
	}
}

// A proof request on a verified channel stamps only the claim and is listed
// as coowner_pending.
func TestCoOwnerRequestTouchesOnlyTheClaim(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	before := k.channel(chID)
	k.yt.ch[chID] = YouTubeChannel{ID: chID, Title: "Renamed", Handle: "@renamed"}
	k.now = k.now.Add(time.Hour)
	if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID}); err != nil {
		t.Fatal(err)
	}
	rec, ch := d.NewChannelRecord(youtubeRef(chID))
	if err := k.db.Get(k.ctx, rec); err != nil {
		t.Fatal(err)
	}
	if ch.Title != before.Title || ch.UpdatedByUserID != alice || ch.ExpiresAt != nil || len(ch.ClaimantUserIDs) != 1 {
		t.Fatalf("touched %+v", ch)
	}
	bobs, _ := k.f.ListMyChannels(k.ctx, bob)
	if len(bobs) != 1 || bobs[0].Status != "coowner_pending" {
		t.Fatalf("%+v", bobs)
	}
}

func TestVerifyErrors(t *testing.T) {
	k := newKit(t)
	_, err := k.f.VerifyChannel(k.ctx, "", dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	_, err = k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: "x"})
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	claim, _ := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	k.setDescription(chID, claim.Code)
	k.yt.err = errBoom
	_, err = k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrYouTubeUnavailable)
	k.yt.err = nil
}

func TestVerifyClaimRace(t *testing.T) {
	k := newKit(t)
	claim, _ := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	k.f.o.YouTube = codeSwapYouTube{k: k, code: claim.Code}
	_, err := k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrClaimExpired)
}

// codeSwapYouTube lets alice's claim expire and re-claims (a new code)
// while still answering with the old code in the description.
type codeSwapYouTube struct {
	k    *kit
	code string
}

func (s codeSwapYouTube) LookupChannel(ctx context.Context, id string) (YouTubeChannel, error) {
	s.k.now = s.k.now.Add(16 * time.Minute)
	s.k.f.o.YouTube = s.k.yt
	if _, err := s.k.f.ClaimChannel(ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: id}); err != nil {
		return YouTubeChannel{}, err
	}
	return YouTubeChannel{ID: id, Title: "Alex Live", Description: s.code}, nil
}

func TestClaimVerifyFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		return func() error {
			for _, loc := range []string{"@alexlive", "@alexlive", chID} { // first, then repeats
				if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: loc}); err != nil {
					return err
				}
			}
			claim, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
			if err != nil {
				return err
			}
			k.setDescription(chID, claim.Code)
			_, err = k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
			return err
		}
	})
}

func TestDatabaseUnavailable(t *testing.T) {
	k := newKit(t)
	k.f.db = func(context.Context) (dal.DB, error) { return nil, errBoom }
	_, err := k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	_, err = k.f.GetChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	_, err = k.f.ListMyChannels(k.ctx, alice)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	_, err = k.f.ListSpaceChannels(k.ctx, alice, space1)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	err = k.f.DeleteUserData(k.ctx, alice)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	_, err = k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	err = k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: "abcdef"})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func TestGetChannelErrors(t *testing.T) {
	k := newKit(t)
	_, err := k.f.GetChannel(k.ctx, "", dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	_, err = k.f.GetChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{})
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.ListMyChannels(k.ctx, "a/b")
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	k.verified(chID)
	k.linked(chID, space1)
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		k.linked(chID, space1)
		k.saveDest(chID, "landscape", canary)
		return func() error {
			if _, err := k.f.ListMyChannels(k.ctx, alice); err != nil {
				return err
			}
			_, err := k.f.GetChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
			return err
		}
	})
}

func TestRemoveOwner(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	req := func(u string) dto4videostreaming.OwnerRequest {
		return dto4videostreaming.OwnerRequest{ChannelID: chID, UserID: u}
	}
	isCode(t, k.f.RemoveOwner(k.ctx, "", req(bob)), dto4videostreaming.ErrUnauthorized)
	isCode(t, k.f.RemoveOwner(k.ctx, alice, dto4videostreaming.OwnerRequest{ChannelID: chID}), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.RemoveOwner(k.ctx, bob, req(alice)), dto4videostreaming.ErrForbidden)
	isCode(t, k.f.RemoveOwner(k.ctx, alice, req(alice)), dto4videostreaming.ErrLastOwner)
	if err := k.f.RemoveOwner(k.ctx, alice, req(bob)); err != nil {
		t.Fatal(err) // not an owner: nothing to do
	}
	if err := k.prove(chID, bob); err != nil {
		t.Fatal(err)
	}
	k.forceOwners(chID, "legacy")
	if err := k.f.RemoveOwner(k.ctx, bob, req("legacy")); err != nil {
		t.Fatal(err)
	}
	if err := k.f.RemoveOwner(k.ctx, bob, req(alice)); err != nil {
		t.Fatal(err)
	}
	if v, _ := k.f.GetChannel(k.ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: chID}); len(v.OwnerUserIDs) != 1 || v.OwnerUserIDs[0] != bob {
		t.Fatalf("owners %v", v.OwnerUserIDs)
	}
	if err := k.prove(chID, alice); err != nil {
		t.Fatal(err) // a removed owner can always prove again
	}
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		if err := k.prove(chID, bob); err != nil {
			t.Fatal(err)
		}
		return func() error { return k.f.RemoveOwner(k.ctx, alice, req(bob)) }
	})
}

// bob verifies while alice's verification is between its checks: alice's
// valid proof then adds her as a co-owner.
type bobFirstYouTube struct {
	k       *kit
	bobCode string
}

func (b bobFirstYouTube) LookupChannel(ctx context.Context, id string) (YouTubeChannel, error) {
	b.k.f.o.YouTube = b.k.yt
	b.k.setDescription(id, b.bobCode)
	if _, err := b.k.f.VerifyChannel(ctx, bob, dto4videostreaming.ChannelRequest{ChannelID: id}); err != nil {
		return YouTubeChannel{}, err
	}
	return YouTubeChannel{ID: id, Title: "Alex Live", Description: "alice code askstage-"}, nil
}

func TestVerifyLosesRace(t *testing.T) {
	k := newKit(t)
	a, _ := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	b, _ := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	k.f.o.YouTube = bobFirstYouTubeWith{bobFirstYouTube{k: k, bobCode: b.Code}, a.Code}
	view, err := k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	if err != nil || len(view.OwnerUserIDs) != 2 || view.OwnerUserIDs[0] != bob {
		t.Fatalf("the later prover joins as co-owner: %+v %v", view.OwnerUserIDs, err)
	}
}

type bobFirstYouTubeWith struct {
	bobFirstYouTube
	aliceCode string
}

func (b bobFirstYouTubeWith) LookupChannel(ctx context.Context, id string) (YouTubeChannel, error) {
	yt, err := b.bobFirstYouTube.LookupChannel(ctx, id)
	yt.Description = b.aliceCode
	return yt, err
}

func TestDefaultsAndOrdering(t *testing.T) {
	f := New(nil, Options{})
	if f.o.Now().IsZero() || f.o.CodePrefix != "askstage-" || f.o.Logger == nil || len(f.newDestinationID()) != 6 || len(f.Presets()) != 8 {
		t.Fatal("defaults")
	}
	k := newKit(t)
	k.verified(chID2) // "Brand"
	k.verified(chID)  // "Alex Live"
	mine, _ := k.f.ListMyChannels(k.ctx, alice)
	if len(mine) != 2 || mine[0].ChannelID != chID {
		t.Fatalf("order %+v", mine)
	}
	start := k.now
	for i, at := range []int{2, 1, 1} {
		k.now = start.Add(time.Duration(at) * time.Minute)
		k.saveDest(chID, "landscape", canary)
		if _, err := k.f.AddBackground(k.ctx, alice, dto4videostreaming.AddBackgroundRequest{ChannelID: chID, MediaID: mediaOK, Title: string(rune('a' + i))}); err != nil {
			t.Fatal(err)
		}
	}
	v := k.channel(chID)
	if !v.Destinations[0].UpdatedAt.Equal(start.Add(time.Minute)) || v.Backgrounds[2].Title != "a" ||
		v.Destinations[0].ID > v.Destinations[1].ID {
		t.Fatalf("order %+v %+v", v.Destinations, v.Backgrounds)
	}
}

// slowYouTube lets the claim expire while YouTube answers.
type slowYouTube struct {
	k    *kit
	code string
}

func (s slowYouTube) LookupChannel(_ context.Context, id string) (YouTubeChannel, error) {
	s.k.now = s.k.now.Add(16 * time.Minute)
	return YouTubeChannel{ID: id, Title: "Alex Live", Description: s.code}, nil
}

func TestVerifyClaimExpiresDuringLookup(t *testing.T) {
	k := newKit(t)
	claim, _ := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: chID})
	k.f.o.YouTube = slowYouTube{k: k, code: claim.Code}
	_, err := k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: chID})
	isCode(t, err, dto4videostreaming.ErrClaimExpired)
}

// racingClaimYouTube makes the same user claim another channel while the
// first claim waits for YouTube: the transaction's cap check refuses it.
type racingClaimYouTube struct {
	k     *kit
	other string
}

func (r racingClaimYouTube) LookupChannel(ctx context.Context, id string) (YouTubeChannel, error) {
	r.k.f.o.YouTube = r.k.yt
	if _, err := r.k.f.ClaimChannel(ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: r.other}); err != nil {
		return YouTubeChannel{}, err
	}
	return r.k.yt.LookupChannel(ctx, id)
}

func TestClaimCapRechecksInTransaction(t *testing.T) {
	k := newKit(t)
	ids := []string{"UCc0000000000000000000c0", "UCc0000000000000000000c1", "UCc0000000000000000000c2", "UCc0000000000000000000c3"}
	for _, id := range ids {
		k.yt.ch[id] = YouTubeChannel{ID: id, Title: id}
	}
	for _, id := range ids[:2] {
		if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: id}); err != nil {
			t.Fatal(err)
		}
	}
	k.f.o.YouTube = racingClaimYouTube{k: k, other: ids[2]}
	_, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: ids[3]})
	isCode(t, err, dto4videostreaming.ErrLimitReached)
}

// A repeat claim by /user/ URL at the 3-claim cap answers the live code.
func TestRepeatUserURLClaimAtCap(t *testing.T) {
	k := newKit(t)
	ids := []string{"UCd0000000000000000000d0", "UCd0000000000000000000d1"}
	for _, id := range ids {
		k.yt.ch[id] = YouTubeChannel{ID: id, Title: id}
	}
	k.yt.ch["user:alexlive"] = k.yt.ch[chID]
	first, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: "https://www.youtube.com/user/alexlive"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if _, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: id}); err != nil {
			t.Fatal(err)
		}
	}
	again, err := k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: "https://www.youtube.com/user/alexlive"})
	if err != nil || again.Code != first.Code {
		t.Fatalf("%+v %v", again, err)
	}
	k.yt.ch["user:other"] = k.yt.ch[chID2]
	_, err = k.f.ClaimChannel(k.ctx, bob, dto4videostreaming.ClaimChannelRequest{Channel: "https://www.youtube.com/user/other"})
	isCode(t, err, dto4videostreaming.ErrLimitReached) // a new channel is still refused
}
