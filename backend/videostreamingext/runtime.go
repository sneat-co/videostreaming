// Package videostreamingext is the videostreaming entry point a Sneat host
// (sneat-go) wires: it builds the facade over the host's database and ports
// and registers the HTTP routes. It depends on dalgo only; the host wraps
// RegisterRoutes into its extension.Config:
//
//	rt := videostreamingext.NewRuntime(dbProvider, auth,
//		videostreamingext.WithSecretSealer(sealerAdapter{box}),
//		videostreamingext.WithSpaceRoles(roles),
//		videostreamingext.WithMediaLibrary(media),
//		videostreamingext.WithSpaceChannelLinks(qnastageLinks), // mandatory
//		videostreamingext.WithYouTubeAPIKey(os.Getenv("VIDEOSTREAMING_YOUTUBE_API_KEY")),
//	)
//	extension.NewExtension(const4videostreaming.ExtensionID, extension.RegisterRoutes(rt.RegisterRoutes))
package videostreamingext

import (
	"log/slog"

	"github.com/sneat-co/videostreaming/backend/api4videostreaming"
	"github.com/sneat-co/videostreaming/backend/facade4videostreaming"
	"github.com/sneat-co/videostreaming/backend/youtube4videostreaming"
)

// Option sets one of the host's ports.
type Option func(*facade4videostreaming.Options)

// WithSecretSealer binds the stream-key cipher (platformcrypto.SecretBox).
func WithSecretSealer(s facade4videostreaming.SecretSealer) Option {
	return func(o *facade4videostreaming.Options) { o.Sealer = s }
}

// WithSpaceRoles binds the user's Space roles.
func WithSpaceRoles(r facade4videostreaming.SpaceRoles) Option {
	return func(o *facade4videostreaming.Options) { o.SpaceRoles = r }
}

// WithSpaceChannelLinks binds the optional Space-side link copy (qnastage).
func WithSpaceChannelLinks(l facade4videostreaming.SpaceChannelLinks) Option {
	return func(o *facade4videostreaming.Options) { o.SpaceLinks = l }
}

// WithMediaLibrary binds the shared media module (sneat-images).
func WithMediaLibrary(m facade4videostreaming.MediaLibrary) Option {
	return func(o *facade4videostreaming.Options) { o.Media = m }
}

// WithYouTube binds a YouTube lookup (tests, or a host-authenticated transport).
func WithYouTube(y facade4videostreaming.YouTube) Option {
	return func(o *facade4videostreaming.Options) { o.YouTube = y }
}

// WithYouTubeAPIKey binds the in-module API-key adapter; an empty key binds
// nothing (claim and verify answer unavailable). Use a key of its own (for
// example VIDEOSTREAMING_YOUTUBE_API_KEY), not qnastage showpurchase's, so
// the two quotas and restrictions stay separate.
func WithYouTubeAPIKey(key string) Option {
	return func(o *facade4videostreaming.Options) {
		if key != "" {
			o.YouTube = youtube4videostreaming.Client{APIKey: key}
		}
	}
}

// WithCodePrefix sets the verification code prefix (default "qnastage-").
func WithCodePrefix(prefix string) Option {
	return func(o *facade4videostreaming.Options) { o.CodePrefix = prefix }
}

// WithPresetBaseURL serves the built-in backgrounds from another base
// (default https://qnastage.tv/assets/stream-backgrounds/).
func WithPresetBaseURL(base string) Option {
	return func(o *facade4videostreaming.Options) { o.PresetBaseURL = base }
}

// WithLogger sets the logger for fixed-code warnings.
func WithLogger(l *slog.Logger) Option {
	return func(o *facade4videostreaming.Options) { o.Logger = l }
}

// Runtime is the wired extension.
type Runtime struct {
	facade *facade4videostreaming.Facade
	api    *api4videostreaming.API
}

// NewRuntime builds the facade and API over the host's database and ports.
func NewRuntime(db facade4videostreaming.DBProvider, auth api4videostreaming.Authenticate, options ...Option) *Runtime {
	var o facade4videostreaming.Options
	for _, option := range options {
		option(&o)
	}
	f := facade4videostreaming.New(db, o)
	return &Runtime{facade: f, api: api4videostreaming.New(f, auth, o.Logger)}
}

// Facade is the facade for trusted host calls: ListSpaceChannels and
// ResolveGoLive (qnastage's StreamChannels port), PrepareSpaceDataCleanup,
// DeleteUserData.
func (r *Runtime) Facade() *facade4videostreaming.Facade { return r.facade }

// RegisterRoutes registers the HTTP routes with the host's handle func.
func (r *Runtime) RegisterRoutes(handle api4videostreaming.HandleFunc) { r.api.RegisterRoutes(handle) }
