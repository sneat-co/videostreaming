package dto4videostreaming

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const canary = "CANARY-k3y-7f9b-x7Qa"

func TestSecretNeverShows(t *testing.T) {
	s := Secret(canary)
	target := StreamTarget{URL: "rtmp://a.rtmp.youtube.com/live2", Key: s}
	req := SaveDestinationRequest{ChannelID: "UCa1B2c3D4e5F6g7H8i9J0kL", Orientation: "landscape", IngestURL: target.URL, Key: s}
	var logs bytes.Buffer
	for _, h := range []slog.Handler{slog.NewTextHandler(&logs, nil), slog.NewJSONHandler(&logs, nil)} {
		slog.New(h).Info("x", "key", s, "target", target, "req", req, "any", any(s))
	}
	j, _ := json.Marshal(map[string]any{"k": s, "t": target, "r": req})
	txt, _ := s.MarshalText()
	out := strings.Join([]string{
		fmt.Sprint(s), fmt.Sprintf("%s %v %+v %#v %q %x %d", s, s, s, s, s, s, s),
		fmt.Sprint(target), fmt.Sprintf("%s %v %+v %#v %q", target, target, target, target, target),
		fmt.Sprintf("%v %+v %#v", req, req, req), s.String(), s.GoString(), target.GoString(),
		string(j), string(txt), logs.String(),
	}, "\n")
	if strings.Contains(out, canary) {
		t.Fatalf("leak:\n%s", out)
	}
	if !strings.Contains(out, Redacted) || !strings.Contains(out, target.URL) {
		t.Fatalf("redaction missing:\n%s", out)
	}
	if s.Reveal() != canary || s.IsEmpty() || !Secret("").IsEmpty() {
		t.Fatal("Reveal")
	}
	var back SaveDestinationRequest
	if err := json.Unmarshal([]byte(`{"key":"`+canary+`"}`), &back); err != nil || back.Key.Reveal() != canary {
		t.Fatalf("unmarshal %v", err)
	}
	if err := json.Unmarshal([]byte(`{"key":1}`), &back); err == nil {
		t.Fatal("non-string key accepted")
	}
}

func TestErrors(t *testing.T) {
	err := Invalid("x %d", 1)
	if !errors.Is(err, ErrBadRequest) || CodeOf(err) != ErrBadRequest || err.Error() != "bad_request: x 1" {
		t.Fatalf("%v", err)
	}
	if CodeOf(errors.New("store down")) != ErrUnavailable || ErrForbidden.Error() != "forbidden" {
		t.Fatal("CodeOf")
	}
}

func TestValidators(t *testing.T) {
	const ch = "UCa1B2c3D4e5F6g7H8i9J0kL"
	ok := []error{
		ValidateChannelID(ch), ValidateDestinationID("aB3dE6"), ValidateBackgroundID("bg_aB3dE6"),
		ValidateRecordID("x", "u_1", 128), ValidateOrientation("portrait"), ValidateText("t", "Studio wall", 40),
		ValidateIngestURL("rtmps://a.rtmps.youtube.com:443/live2"), ValidateStreamKey("abcd-efgh-1234"),
		ChannelRequest{ChannelID: ch}.Validate(), ClaimChannelRequest{Channel: "@x"}.Validate(),
		OwnerRequest{ChannelID: ch, UserID: "u"}.Validate(), SpaceLinkRequest{ChannelID: ch, SpaceID: "s"}.Validate(),
		DestinationRequest{ChannelID: ch, DestinationID: "aB3dE6"}.Validate(), BackgroundRequest{ChannelID: ch, BackgroundID: "bg_aB3dE6"}.Validate(),
		AddBackgroundRequest{ChannelID: ch, MediaID: "m_1", Focus: &Focus{X: 1, Y: 0}}.Validate(), AddBackgroundRequest{ChannelID: ch, MediaID: "m_1"}.Validate(),
		SaveDestinationRequest{ChannelID: ch, DestinationID: "aB3dE6", Orientation: "landscape", IngestURL: "rtmp://h/app", Key: "k"}.Validate(),
		BackgroundChoice{Preset: "p"}.Validate(),
	}
	for i, err := range ok {
		if err != nil {
			t.Errorf("ok #%d: %v", i, err)
		}
	}
	on := true
	if (SetDefaultsRequest{ChannelID: ch, VerticalByDefault: &on}).Validate() != nil || (SetDefaultsRequest{ChannelID: ch, Background: &BackgroundChoice{Preset: "p"}}).Validate() != nil {
		t.Error("set defaults")
	}
	save := SaveDestinationRequest{ChannelID: ch, Orientation: "landscape", IngestURL: "rtmp://h/app", Key: "k"}
	bad := []error{
		ValidateChannelID("UC1"), ValidateDestinationID("abc"), ValidateBackgroundID("abcdef"),
		ValidateRecordID("x", "", 9), ValidateRecordID("x", "a/b", 9), ValidateRecordID("x", "a.b", 9), ValidateRecordID("x", " a", 9), ValidateRecordID("x", "abcdefghij", 9),
		ValidateOrientation("square"), ValidateText("t", strings.Repeat("a", 41), 40), ValidateText("t", "a\nb", 40), ValidateText("t", "\xff", 40),
		ValidateIngestURL(""), ValidateIngestURL("rtmp://" + strings.Repeat("a", 512)), ValidateIngestURL("http://h/app"), ValidateIngestURL("rtmp:///app"),
		ValidateIngestURL("rtmp://u:p@h/app"), ValidateIngestURL("rtmp://h/app?key=1"), ValidateIngestURL("rtmp://h/app#k"), ValidateIngestURL("rtmp://h/app?"),
		ValidateIngestURL("rtmp://h\x7f/app"),
		ValidateStreamKey(""), ValidateStreamKey(Secret(strings.Repeat("k", 513))), ValidateStreamKey("a b"), ValidateStreamKey("a/b"), ValidateStreamKey("a\x7f"), ValidateStreamKey("ключ"),
		ChannelRequest{}.Validate(), ClaimChannelRequest{Channel: " "}.Validate(), ClaimChannelRequest{Channel: strings.Repeat("a", 257)}.Validate(),
		OwnerRequest{UserID: "u"}.Validate(), OwnerRequest{ChannelID: ch}.Validate(),
		SpaceLinkRequest{SpaceID: "s"}.Validate(), SpaceLinkRequest{ChannelID: ch}.Validate(),
		DestinationRequest{DestinationID: "aB3dE6"}.Validate(), DestinationRequest{ChannelID: ch}.Validate(),
		BackgroundRequest{BackgroundID: "bg_aB3dE6"}.Validate(), BackgroundRequest{ChannelID: ch}.Validate(),
		AddBackgroundRequest{MediaID: "m"}.Validate(), AddBackgroundRequest{ChannelID: ch, MediaID: "a b"}.Validate(),
		AddBackgroundRequest{ChannelID: ch, MediaID: "m", Title: strings.Repeat("t", 41)}.Validate(),
		AddBackgroundRequest{ChannelID: ch, MediaID: "m", Focus: &Focus{X: 1.1}}.Validate(), Focus{Y: -0.1}.Validate(),
		BackgroundChoice{Preset: "p", BackgroundID: "b"}.Validate(),
		SetDefaultsRequest{}.Validate(), SetDefaultsRequest{ChannelID: ch}.Validate(),
		SetDefaultsRequest{ChannelID: ch, Background: &BackgroundChoice{}}.Validate(),
		SetDefaultsRequest{ChannelID: ch, Background: &BackgroundChoice{Preset: "p", BackgroundID: "b"}}.Validate(),
	}
	for _, mut := range []func(*SaveDestinationRequest){
		func(r *SaveDestinationRequest) { r.ChannelID = "" },
		func(r *SaveDestinationRequest) { r.DestinationID = "x" },
		func(r *SaveDestinationRequest) { r.Orientation = "" },
		func(r *SaveDestinationRequest) { r.Label = strings.Repeat("l", 41) },
		func(r *SaveDestinationRequest) { r.IngestURL = "ftp://h" },
		func(r *SaveDestinationRequest) { r.Key = "" },
	} {
		r := save
		mut(&r)
		bad = append(bad, r.Validate())
	}
	for i, err := range bad {
		if !errors.Is(err, ErrBadRequest) {
			t.Errorf("bad #%d accepted: %v", i, err)
		}
	}
	if !(BackgroundChoice{}).IsEmpty() || (BackgroundChoice{Preset: "p"}).IsEmpty() {
		t.Error("IsEmpty")
	}
}

func TestUnavailableCauses(t *testing.T) {
	inner := errors.New("store down: secret detail")
	err := Unavailable(CauseStore, inner)
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, inner) || CauseOf(err) != "store" || CodeOf(err) != ErrUnavailable ||
		strings.Contains(err.Error(), "secret") || err.Error() != "unavailable (store)" {
		t.Fatalf("%v", err)
	}
	yt := YouTubeUnavailable(inner)
	if CodeOf(yt) != ErrYouTubeUnavailable || CauseOf(yt) != CauseYouTube {
		t.Fatalf("%v", yt)
	}
	if CauseOf(ErrForbidden) != "" || ErrTooManyRequests.Status != 429 {
		t.Fatal("no cause")
	}
}

func TestSetDefaultsDestinationsValidate(t *testing.T) {
	const ch = "UCa1B2c3D4e5F6g7H8i9J0kL"
	ids := func(v ...string) *[]string { return &v }
	str := func(v string) *string { return &v }
	for i, r := range []SetDefaultsRequest{
		{ChannelID: ch, LandscapeDestinationIDs: ids("aB3dE6", "aB3dE7")},
		{ChannelID: ch, LandscapeDestinationIDs: ids()},
		{ChannelID: ch, PortraitDestinationID: str("")},
		{ChannelID: ch, PortraitDestinationID: str("aB3dE6")},
	} {
		if err := r.Validate(); err != nil {
			t.Errorf("ok #%d: %v", i, err)
		}
	}
	for i, r := range []SetDefaultsRequest{
		{ChannelID: ch, LandscapeDestinationIDs: ids("aB3dE6", "aB3dE7", "aB3dE8")},
		{ChannelID: ch, LandscapeDestinationIDs: ids("x")},
		{ChannelID: ch, LandscapeDestinationIDs: ids("aB3dE6", "aB3dE6")},
		{ChannelID: ch, PortraitDestinationID: str("x")},
		{ChannelID: ch, LandscapeDestinationIDs: ids("aB3dE6"), PortraitDestinationID: str("aB3dE6")},
	} {
		if !errors.Is(r.Validate(), ErrBadRequest) {
			t.Errorf("bad #%d accepted", i)
		}
	}
}
