package facade4videostreaming

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
)

// The ports the sneat-go host binds. Each is small and carries primitives or
// this module's own types; none leaks another module's DBO.

// SecretBinding is the associated data a sealed key is bound to. Its fields
// are those of sneat-go-host/platformcrypto.SecretBinding, so the host's
// adapter is a plain struct conversion.
type SecretBinding struct {
	Purpose    string
	AccountID  string
	Provider   string
	KeyVersion string
}

// SecretEnvelope is a sealed value, field for field
// platformcrypto.SecretEnvelope.
type SecretEnvelope struct {
	Format      int
	RootVersion string
	Nonce       []byte
	Ciphertext  []byte
}

// SecretSealer seals and opens stream keys. The host binds it to
// platformcrypto.SecretBox (root SNEAT_PLATFORM_CRYPTO_KEY, HKDF purpose key).
// Open must fail for an envelope under any other binding.
type SecretSealer interface {
	Seal(binding SecretBinding, plaintext []byte) (SecretEnvelope, error)
	Open(binding SecretBinding, envelope SecretEnvelope) ([]byte, error)
}

// SpaceRoles answers a user's roles in a Space (the user record's copy),
// as amastage's facade4amastage.SpaceRoles does.
type SpaceRoles interface {
	SpaceRoles(ctx context.Context, userID, spaceID string) ([]string, error)
}

// SpaceChannelLinks writes the Space-side copy of a link (amastage's
// spaces/{spaceID}/ext/amastage `channels` list), in the SAME transaction as
// the channel's own link. It is mandatory (orchestrator ruling r1): link,
// unlink and deleting a linked channel answer ErrUnavailable without it.
// ListSpaceChannels and Space cleanup read the channel's own spaceIDs index.
//
// The facade calls it once per transaction, after every one of its own reads
// and before its first write, so an implementation may read and then write
// in tx (Firestore's reads-before-writes rule holds for the transaction as a
// whole). UnlinkChannel gets every Space at once (DeleteChannel unlinks up to
// 20) so it can read them all before writing.
type SpaceChannelLinks interface {
	LinkChannel(ctx context.Context, tx dal.ReadwriteTransaction, spaceID string, channel ChannelLink) error
	UnlinkChannel(ctx context.Context, tx dal.ReadwriteTransaction, spaceIDs []string, channel ChannelLink) error
}

// ChannelLink names the channel a Space links to.
type ChannelLink struct {
	Platform  string
	ChannelID string
	Handle    string
}

// MediaAsset is the finalized media record's metadata (sneat-images
// dbo4media.MediaAsset), read without fetching the image.
type MediaAsset struct {
	MediaID     string
	Status      string // "ready" once finalized
	Access      string // "public" required for stream backgrounds
	ContentType string
	Size        int64
	Width       int
	Height      int
	CreatedBy   string
}

// MediaTarget is a media link target (sneat-images models4media.Target).
type MediaTarget struct {
	Scope string // "root"
	Type  string // "videostreaming.channelBackground"
	ID    string // "youtube/{channelID}/{backgroundID}"
}

// MediaLibrary is the shared media module. The host binds it to
// sneat-images facade4media (and registers a link adapter and authorizer for
// the target type "videostreaming.channelBackground" there).
type MediaLibrary interface {
	// Asset reads the finalized asset record; ErrMediaNotFound when none.
	Asset(ctx context.Context, mediaID string) (MediaAsset, error)
	// Link adds a durable link; requestID makes a retry idempotent.
	Link(ctx context.Context, userID, requestID, mediaID string, target MediaTarget, role string) error
	// Unlink removes the link of mediaID on target; the media module's orphan
	// grace then purges. It is called AFTER the background record is deleted
	// (see DeleteBackground), so the host's target adapter must take mediaID
	// from this call, not read it from the background record.
	Unlink(ctx context.Context, userID, mediaID string, target MediaTarget, role string) error
	// VariantURL is the public URL of a variant, e.g.
	// https://media.sneat.co/m/{mediaID}/stream-landscape.
	VariantURL(mediaID, variant string) string
}

// ErrMediaNotFound is the MediaLibrary answer for an unknown mediaID.
var ErrMediaNotFound = errors.New("media not found")

// YouTubeChannel is the public snippet of a channel (channels.list).
type YouTubeChannel struct {
	ID          string
	Title       string
	Handle      string // snippet.customUrl, e.g. "@alexlive"
	Description string
}

// YouTube looks up a public channel by ID or @handle. The module ships an
// API-key adapter (youtube4videostreaming.Client).
type YouTube interface {
	// LookupChannel takes "UC…", "@handle" or "user:name" (legacy username);
	// ErrYouTubeChannelNotFound when none.
	LookupChannel(ctx context.Context, idOrHandle string) (YouTubeChannel, error)
}

// ErrYouTubeChannelNotFound is the YouTube answer for no such channel.
var ErrYouTubeChannelNotFound = errors.New("youtube channel not found")
