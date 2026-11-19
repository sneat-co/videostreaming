package dbo4videostreaming

import (
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

var now = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

func verified() *ChannelDbo {
	ch := &ChannelDbo{
		Platform: "youtube", Title: "Alex Live", Handle: "@alexlive",
		Verification:      Verification{Status: "verified", Method: "description_code", VerifiedAt: &now, VerifiedByUserID: "u"},
		OwnerUserIDs:      []string{"u"},
		Spaces:            map[string]SpaceLink{"s2": {LinkedAt: now, LinkedByUserID: "u"}, "s1": {LinkedAt: now, LinkedByUserID: "u"}},
		DefaultBackground: dto4videostreaming.BackgroundChoice{Preset: "sunrise-soft"},
		CreatedAt:         now, CreatedByUserID: "u", UpdatedAt: now, UpdatedByUserID: "u",
	}
	ch.SyncIndexes()
	return ch
}

func pending() *ChannelDbo {
	ch := verified()
	exp := now.Add(time.Minute)
	ch.Verification = Verification{Status: "pending", Method: "description_code", Claims: map[string]Claim{"u": {Code: "c", ExpiresAt: exp}}}
	ch.OwnerUserIDs, ch.Spaces, ch.ExpiresAt = nil, nil, &exp
	ch.SyncIndexes()
	return ch
}

func TestChannelValidate(t *testing.T) {
	if err := verified().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := pending().Validate(); err != nil {
		t.Fatal(err)
	}
	if v := verified(); v.SpaceIDs[0] != "s1" || !v.IsOwner("u") || v.IsOwner("x") || pending().IsOwner("u") {
		t.Fatal("helpers")
	}
	bad := map[string]func(*ChannelDbo){
		"platform":    func(c *ChannelDbo) { c.Platform = "twitch" },
		"title":       func(c *ChannelDbo) { c.Title = "" },
		"long title":  func(c *ChannelDbo) { c.Title = strings.Repeat("t", 201) },
		"handle":      func(c *ChannelDbo) { c.Handle = strings.Repeat("h", 101) },
		"method":      func(c *ChannelDbo) { c.Verification.Method = "oauth" },
		"status":      func(c *ChannelDbo) { c.Verification.Status = "x" },
		"no owner":    func(c *ChannelDbo) { c.OwnerUserIDs = nil },
		"claims kept": func(c *ChannelDbo) { c.Verification.Claims = map[string]Claim{"x": {}} },
		"expiry kept": func(c *ChannelDbo) { c.ExpiresAt = &now },
		"6 owners":    func(c *ChannelDbo) { c.OwnerUserIDs = []string{"1", "2", "3", "4", "5", "6"} },
		"21 spaces": func(c *ChannelDbo) {
			c.Spaces = map[string]SpaceLink{}
			for i := 0; i < 21; i++ {
				c.Spaces[string(rune('a'+i))] = SpaceLink{}
			}
			c.SyncIndexes()
		},
		"index drift":    func(c *ChannelDbo) { c.SpaceIDs = []string{"s1"} },
		"default":        func(c *ChannelDbo) { c.DefaultBackground = dto4videostreaming.BackgroundChoice{} },
		"3 landscape":    func(c *ChannelDbo) { c.DefaultDestinationIDs.Landscape = []string{"a", "b", "c"} },
		"vertical alone": func(c *ChannelDbo) { c.VerticalByDefault = true },
		"audit":          func(c *ChannelDbo) { c.UpdatedByUserID = "" },
		"stray proof":    func(c *ChannelDbo) { c.OwnerProofs = map[string]time.Time{"x": now} },
	}
	for name, mut := range bad {
		c := verified()
		mut(c)
		if c.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	badPending := map[string]func(*ChannelDbo){
		"owners":    func(c *ChannelDbo) { c.OwnerUserIDs = []string{"u"} },
		"no expiry": func(c *ChannelDbo) { c.ExpiresAt = nil },
		"claim":     func(c *ChannelDbo) { c.Verification.Claims = map[string]Claim{"u": {}} },
		"11 claims": func(c *ChannelDbo) {
			for i := 0; i < 11; i++ {
				c.Verification.Claims[string(rune('a'+i))] = Claim{Code: "c", ExpiresAt: now}
			}
			c.SyncIndexes()
		},
	}
	for name, mut := range badPending {
		c := pending()
		mut(c)
		if c.Validate() == nil {
			t.Errorf("pending %s accepted", name)
		}
	}
}

func TestBackgroundRef(t *testing.T) {
	for _, ok := range []dto4videostreaming.BackgroundChoice{{Preset: "coral-calm"}, {BackgroundID: "bg_x"}} {
		if err := ValidateBackgroundRef(ok); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range []dto4videostreaming.BackgroundChoice{{}, {Preset: "a", BackgroundID: "b"}, {Preset: "nope"}} {
		if ValidateBackgroundRef(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func dest() *DestinationDbo {
	return &DestinationDbo{
		Platform: "youtube", Orientation: "portrait", Label: "Vertical", IngestURL: "rtmp://a.rtmp.youtube.com/live2", KeyLast4: "9pLm",
		KeyEnvelope: KeyEnvelope{Format: 1, RootVersion: "1", Nonce: []byte("n"), Ciphertext: []byte("c")}, KeyVersion: 1, Source: "pasted",
		CreatedAt: now, CreatedByUserID: "u", UpdatedAt: now, UpdatedByUserID: "u",
	}
}

func TestDestinationValidate(t *testing.T) {
	if err := dest().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*DestinationDbo){
		"platform":    func(d *DestinationDbo) { d.Platform = "" },
		"orientation": func(d *DestinationDbo) { d.Orientation = "" },
		"label":       func(d *DestinationDbo) { d.Label = strings.Repeat("l", 41) },
		"url":         func(d *DestinationDbo) { d.IngestURL = "rtmp://h/a?k=1" },
		"last4":       func(d *DestinationDbo) { d.KeyLast4 = "abc" },
		"version":     func(d *DestinationDbo) { d.KeyVersion = 0 },
		"cipher":      func(d *DestinationDbo) { d.KeyEnvelope.Ciphertext = nil },
		"source":      func(d *DestinationDbo) { d.Source = "oauth" },
		"audit":       func(d *DestinationDbo) { d.CreatedAt = time.Time{} },
	} {
		d := dest()
		mut(d)
		if d.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestBackgroundValidate(t *testing.T) {
	ok := func() *BackgroundDbo {
		return &BackgroundDbo{Title: "Wall", MediaID: "m", Width: 3000, Height: 2000, Focus: &dto4videostreaming.Focus{X: 0.5, Y: 0.5}, CreatedAt: now, CreatedByUserID: "u"}
	}
	if err := ok().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*BackgroundDbo){
		"title":      func(b *BackgroundDbo) { b.Title = "" },
		"long title": func(b *BackgroundDbo) { b.Title = strings.Repeat("t", 41) },
		"media":      func(b *BackgroundDbo) { b.MediaID = "" },
		"small":      func(b *BackgroundDbo) { b.Width = 1000 },
		"focus":      func(b *BackgroundDbo) { b.Focus = &dto4videostreaming.Focus{X: 2} },
		"audit":      func(b *BackgroundDbo) { b.CreatedByUserID = "" },
	} {
		b := ok()
		mut(b)
		if b.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestImageSizeEdges(t *testing.T) {
	for _, ok := range [][2]int{{1920, 1080}, {1080, 1920}, {4096, 1080}, {1080, 4096}, {2000, 2000}} {
		if err := ValidateImageSize(ok[0], ok[1]); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][2]int{{1919, 1080}, {1920, 1079}, {1080, 1919}, {1079, 1920}, {4097, 2000}, {2000, 4097}, {0, 0}} {
		if ValidateImageSize(bad[0], bad[1]) == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestEvent(t *testing.T) {
	ev := NewEvent("key_used", "u", now)
	if err := ev.Validate(); err != nil || !ev.ExpiresAt.Equal(now.Add(400*24*time.Hour)) {
		t.Fatal(err)
	}
	if (&EventDbo{Action: "nope", ByUserID: "u", At: now, ExpiresAt: now}).Validate() == nil {
		t.Error("unknown action")
	}
	ev.ExpiresAt = now
	if ev.Validate() == nil {
		t.Error("TTL")
	}
}

func TestHandleValidate(t *testing.T) {
	ok := HandleDbo{ChannelID: "UCa1B2c3D4e5F6g7H8i9J0kL", Handle: "@AlexLive", UpdatedAt: now}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]func(h *HandleDbo){
		"channelID":  func(h *HandleDbo) { h.ChannelID = "UCshort" },
		"no @":       func(h *HandleDbo) { h.Handle = "alexlive" },
		"bare @":     func(h *HandleDbo) { h.Handle = "@" },
		"too long":   func(h *HandleDbo) { h.Handle = "@" + strings.Repeat("a", 100) },
		"no updated": func(h *HandleDbo) { h.UpdatedAt = time.Time{} },
		"slash":      func(h *HandleDbo) { h.Handle = "@alex/live" },
		"space":      func(h *HandleDbo) { h.Handle = "@alex live" },
	} {
		h := ok
		bad(&h)
		if h.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
