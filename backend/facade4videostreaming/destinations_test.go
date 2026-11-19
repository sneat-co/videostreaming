package facade4videostreaming

import (
	"bytes"
	"testing"

	"github.com/dal-go/record"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func TestSaveReplaceForgetDestination(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	land := k.saveDest(chID, "landscape", canary)
	if land.KeyLast4 != "x7Qa" || land.KeyVersion != 1 || land.Platform != "youtube" || land.Orientation != "landscape" || len(land.ID) != 6 {
		t.Fatalf("saved %+v", land)
	}
	land2 := k.saveDest(chID, "landscape", "short-key")
	if land2.KeyLast4 != "" {
		t.Fatalf("short key shows last 4: %+v", land2)
	}
	port := k.saveDest(chID, "portrait", "PORTRAIT-key-0000-9pLm")
	v := k.channel(chID)
	if len(v.Destinations) != 3 || len(v.DefaultDestinations.Landscape) != 1 || v.DefaultDestinations.Landscape[0] != land.ID || v.DefaultDestinations.Portrait != port.ID {
		t.Fatalf("defaults %+v", v)
	}
	// replace: version up, new ciphertext, defaults kept
	rep, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{
		ChannelID: chID, DestinationID: land.ID, Orientation: "landscape", IngestURL: "rtmps://a.rtmps.youtube.com:443/live2", Key: "NEW-key-0000-0000-abcd"})
	if err != nil || rep.KeyVersion != 2 || rep.KeyLast4 != "abcd" || rep.ID != land.ID {
		t.Fatalf("replace %+v %v", rep, err)
	}
	// the old envelope does not open under the new version's binding
	rec, dest := d.NewDestinationRecord(youtubeRef(chID), land.ID)
	if err := k.db.Get(k.ctx, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := k.sealer.Open(binding(youtubeRef(chID), land.ID, 1), SecretEnvelope(dest.KeyEnvelope)); err == nil {
		t.Fatal("version binding not enforced")
	}
	if _, err := k.sealer.Open(binding(youtubeRef(chID2), land.ID, 2), SecretEnvelope(dest.KeyEnvelope)); err == nil {
		t.Fatal("channel binding not enforced")
	}
	// switching orientation moves the default
	if _, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{
		ChannelID: chID, DestinationID: port.ID, Orientation: "landscape", IngestURL: "rtmp://live.twitch.tv/app", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	v = k.channel(chID)
	if v.DefaultDestinations.Portrait != "" {
		t.Fatalf("portrait default kept %+v", v.DefaultDestinations)
	}
	for _, dv := range v.Destinations {
		if dv.ID == port.ID && dv.Platform != "custom" {
			t.Fatalf("platform %+v", dv)
		}
	}
	// forget
	for _, id := range []string{land.ID, land.ID} { // the second is a no-op
		if err := k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if v = k.channel(chID); len(v.Destinations) != 2 || len(v.DefaultDestinations.Landscape) != 0 {
		t.Fatalf("after forget %+v", v)
	}
	want := []string{"key_forgotten", "key_replaced", "key_replaced", "key_saved", "key_saved", "key_saved", "verified"}
	if got := k.events(chID); len(got) != len(want) {
		t.Fatalf("events %v", got)
	}
}

func TestForgetPortraitTurnsVerticalOff(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	port := k.saveDest(chID, "portrait", canary)
	on := true
	if err := k.f.SetDefaults(k.ctx, alice, dto4videostreaming.SetDefaultsRequest{ChannelID: chID, VerticalByDefault: &on}); err != nil {
		t.Fatal(err)
	}
	if err := k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: port.ID}); err != nil {
		t.Fatal(err)
	}
	if v := k.channel(chID); v.VerticalByDefault {
		t.Fatal("vertical stays on without a portrait destination")
	}
}

func TestSaveDestinationErrors(t *testing.T) {
	k := newKit(t)
	ok := dto4videostreaming.SaveDestinationRequest{ChannelID: chID, Orientation: "landscape", IngestURL: ingest, Key: canary}
	_, err := k.f.SaveDestination(k.ctx, "", ok)
	isCode(t, err, dto4videostreaming.ErrUnauthorized)
	bad := ok
	bad.IngestURL = "rtmp://user:pw@a.rtmp.youtube.com/live2"
	_, err = k.f.SaveDestination(k.ctx, alice, bad)
	isCode(t, err, dto4videostreaming.ErrBadRequest)
	_, err = k.f.SaveDestination(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrChannelNotFound)
	k.verified(chID)
	_, err = k.f.SaveDestination(k.ctx, bob, ok)
	isCode(t, err, dto4videostreaming.ErrForbidden)
	missing := ok
	missing.DestinationID = "zzzzzz"
	_, err = k.f.SaveDestination(k.ctx, alice, missing)
	isCode(t, err, dto4videostreaming.ErrNotFound)
	k.sealer.failSeal = true
	_, err = k.f.SaveDestination(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	k.sealer.failSeal = false
	for i := 0; i < 6; i++ {
		k.saveDest(chID, "landscape", canary)
	}
	_, err = k.f.SaveDestination(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrLimitReached)
	k.f.o.Sealer = nil
	_, err = k.f.SaveDestination(k.ctx, alice, ok)
	isCode(t, err, dto4videostreaming.ErrUnavailable)
}

func TestForgetDestinationErrors(t *testing.T) {
	k := newKit(t)
	isCode(t, k.f.ForgetDestination(k.ctx, "", dto4videostreaming.DestinationRequest{}), dto4videostreaming.ErrUnauthorized)
	isCode(t, k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID}), dto4videostreaming.ErrBadRequest)
	isCode(t, k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: "abcdef"}), dto4videostreaming.ErrChannelNotFound)
}

func TestDestinationFaults(t *testing.T) {
	sweepAll(t, func(k *kit) func() error {
		k.verified(chID)
		first := k.saveDest(chID, "landscape", canary)
		return func() error {
			if _, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{ChannelID: chID, Orientation: "portrait", IngestURL: ingest, Key: canary}); err != nil {
				return err
			}
			if _, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{ChannelID: chID, DestinationID: first.ID, Orientation: "landscape", IngestURL: ingest, Key: canary}); err != nil {
				return err
			}
			return k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: first.ID})
		}
	})
}

// The stored destination holds the key only as ciphertext.
func TestStoredDestinationHasNoPlaintext(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	v := k.saveDest(chID, "landscape", canary)
	rec := record.NewRecordWithData(d.NewDestinationKey(youtubeRef(chID), v.ID), new(dbo4videostreaming.DestinationDbo))
	if err := k.db.Get(k.ctx, rec); err != nil {
		t.Fatal(err)
	}
	assertNoCanary(t, "stored destination", rec.Data(), true)
}

// The envelope is bound to its channel, destination, purpose and version,
// and a Replace seals with a new nonce.
func TestEnvelopeBinding(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	v := k.saveDest(chID, "landscape", canary)
	read := func() dbo4videostreaming.KeyEnvelope {
		rec, dest := d.NewDestinationRecord(youtubeRef(chID), v.ID)
		if err := k.db.Get(k.ctx, rec); err != nil {
			t.Fatal(err)
		}
		return dest.KeyEnvelope
	}
	first := read()
	ok := binding(youtubeRef(chID), v.ID, 1)
	if plain, err := k.sealer.Open(ok, SecretEnvelope(first)); err != nil || string(plain) != canary {
		t.Fatalf("open %v", err)
	}
	otherDest, otherPurpose, otherProvider := ok, ok, ok
	otherDest.AccountID = youtubeRef(chID).AccountID("zzzzzz")
	otherPurpose.Purpose = "bookius.google-token"
	otherProvider.Provider = "twitch"
	for name, b := range map[string]SecretBinding{"destination": otherDest, "purpose": otherPurpose, "provider": otherProvider} {
		if _, err := k.sealer.Open(b, SecretEnvelope(first)); err == nil {
			t.Errorf("%s mismatch opened", name)
		}
	}
	if ok.Purpose != "videostreaming.stream-key" || ok.AccountID != "youtube/"+chID+"/"+v.ID || ok.Provider != "youtube" || ok.KeyVersion != "1" {
		t.Fatalf("binding %+v", ok)
	}
	if _, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{ChannelID: chID, DestinationID: v.ID, Orientation: "landscape", IngestURL: ingest, Key: canary}); err != nil {
		t.Fatal(err)
	}
	second := read()
	if bytes.Equal(first.Nonce, second.Nonce) || bytes.Equal(first.Ciphertext, second.Ciphertext) {
		t.Fatal("replace reused the nonce or the ciphertext")
	}
}

// Three ID collisions in a row answer unavailable instead of overwriting.
func TestDestinationIDCollision(t *testing.T) {
	k := newKit(t)
	k.verified(chID)
	k.f.o.Random = func(b []byte) { clear(b) } // the same ID every time
	k.saveDest(chID, "landscape", canary)
	_, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{ChannelID: chID, Orientation: "landscape", IngestURL: ingest, Key: canary})
	isCode(t, err, dto4videostreaming.ErrUnavailable)
	if v := k.channel(chID); len(v.Destinations) != 1 || v.Destinations[0].KeyVersion != 1 {
		t.Fatalf("overwritten %+v", v.Destinations)
	}
}
