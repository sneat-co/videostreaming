package videostreamingext

import (
	"context"
	"log/slog"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/videostreaming/backend/api4videostreaming"
	"github.com/sneat-co/videostreaming/backend/facade4videostreaming"
	"github.com/sneat-co/videostreaming/backend/youtube4videostreaming"
)

type (
	sealer struct {
		facade4videostreaming.SecretSealer
	}
	roles struct{}
	links struct {
		facade4videostreaming.SpaceChannelLinks
	}
	media struct {
		facade4videostreaming.MediaLibrary
	}
	tube struct{ facade4videostreaming.YouTube }
)

func (roles) SpaceRoles(context.Context, string, string) ([]string, error) { return nil, nil }

func TestOptionsAndRoutes(t *testing.T) {
	var o facade4videostreaming.Options
	for _, opt := range []Option{WithSecretSealer(sealer{}), WithSpaceRoles(roles{}), WithSpaceChannelLinks(links{}), WithMediaLibrary(media{}), WithYouTube(tube{}), WithCodePrefix("x-"), WithPresetBaseURL("https://cdn/"), WithLogger(slog.Default())} {
		opt(&o)
	}
	if o.Sealer == nil || o.SpaceRoles == nil || o.SpaceLinks == nil || o.Media == nil || o.YouTube == nil || o.CodePrefix != "x-" || o.PresetBaseURL != "https://cdn/" || o.Logger == nil {
		t.Fatalf("%+v", o)
	}
	o = facade4videostreaming.Options{}
	WithYouTubeAPIKey("")(&o)
	if o.YouTube != nil {
		t.Fatal("empty key bound")
	}
	WithYouTubeAPIKey("k")(&o)
	if c, ok := o.YouTube.(youtube4videostreaming.Client); !ok || c.APIKey != "k" {
		t.Fatalf("%+v", o.YouTube)
	}
	rt := NewRuntime(func(context.Context) (dal.DB, error) { return nil, nil }, func(*http.Request) (string, error) { return "u", nil }, WithCodePrefix("x-"))
	if rt.Facade() == nil {
		t.Fatal("facade")
	}
	var paths []string
	rt.RegisterRoutes(func(method, path string, h http.HandlerFunc) {
		if h == nil {
			t.Errorf("%s has no handler", path)
		}
		paths = append(paths, method+" "+path)
	})
	if len(paths) != len(api4videostreaming.Routes()) || paths[0] != "GET /v0/videostreaming/my_channels" {
		t.Fatalf("%v", paths)
	}
}
