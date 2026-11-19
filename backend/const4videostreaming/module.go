// Package const4videostreaming holds the videostreaming extension's names,
// paths and limits: the values of the approved storage layout
// (videostreaming-channel-storage-proposal, founder approval 2026-11-19).
package const4videostreaming

import "time"

// ExtensionID is this extension's canonical id: the value registered with
// the platform and the document ID under the `ext` root collection.
const ExtensionID = "videostreaming"

// Collection names along ext/videostreaming/platforms/{platform}/channels/{channelID}/…
const (
	ExtCollection          = "ext"
	PlatformsCollection    = "platforms"
	ChannelsCollection     = "channels"
	DestinationsCollection = "destinations"
	BackgroundsCollection  = "backgrounds"
	EventsCollection       = "streamEvents"
	// HandlesCollection is the handle lookup index:
	// ext/videostreaming/platforms/{platform}/handles/{handleLower}.
	HandlesCollection = "handles"
)

// PlatformYouTube is the only platform of the MVP. Twitch, Kick etc. become
// sibling documents under platforms/ later.
const PlatformYouTube = "youtube"

// Caps per channel (approved 2026-11-19).
const (
	MaxDestinations  = 6
	MaxBackgrounds   = 5
	MaxOwners        = 5
	MaxLinkedSpaces  = 20
	MaxSpaceChannels = 5 // channels linked to one Space
	MaxPendingClaims = 10
	MaxClaimsPerUser = 3 // live claims of one user across channels

	// MaxLandscapeTargets is the simulcast limit at go-live; MaxPortraitTargets the vertical one.
	MaxLandscapeTargets = 2
	MaxPortraitTargets  = 1
)

// Text limits.
const (
	MaxLabelRunes      = 40
	MaxTitleRunes      = 40
	MaxChannelTitle    = 100 // runes, as YouTube allows
	MaxHandleBytes     = 100
	MaxUserIDBytes     = 128
	MaxSpaceIDBytes    = 128
	MaxIngestURLBytes  = 512
	MaxStreamKeyBytes  = 512
	MaxMediaIDBytes    = 128
	MaxShowIDBytes     = 128
	MaxChannelLocator  = 256
	StreamKeyLast4From = 12 // keys shorter than this show no last 4
)

// Background image limits (the media module allows 15 MB; we cap lower).
const (
	MaxBackgroundBytes = 8 << 20
	MinShortSidePixels = 1080
	MinLongSidePixels  = 1920
	MaxLongSidePixels  = 4096
)

// Content types accepted for a custom background.
const (
	ContentTypeJPEG = "image/jpeg"
	ContentTypePNG  = "image/png"
)

// Durations.
const (
	ClaimTTL = 15 * time.Minute
	// VerifyInterval is the least time between two YouTube checks of one claim.
	VerifyInterval = 10 * time.Second
	// StaleClaimAge is how old an unchecked claim must be to be evicted from a full channel.
	StaleClaimAge = 5 * time.Minute
	AuditTTL      = 400 * 24 * time.Hour
)

// SecretPurpose is the SecretBox purpose of a saved stream key. The account
// ID of the binding is "youtube/{channelID}/{destinationID}".
const SecretPurpose = "videostreaming.stream-key"

// Media module names.
const (
	MediaTargetScope = "root"
	MediaTargetType  = "videostreaming.channelBackground"
	MediaRole        = "background"
	MediaStatusReady = "ready"
	MediaAccessPub   = "public"

	VariantLandscape = "stream-landscape" // 1920x1080, cover
	VariantPortrait  = "stream-portrait"  // 1080x1920, cover
	VariantThumbnail = "thumbnail"        // 240x240, cover (existing sneat-images variant)
)

// Space roles that may use a linked channel.
const (
	SpaceRoleOwner = "owner"
	SpaceRoleAdmin = "admin"
)

// Orientation of a destination (and of a background variant).
const (
	OrientationLandscape = "landscape"
	OrientationPortrait  = "portrait"
)

// Verification statuses and methods of a channel.
const (
	VerificationPending  = "pending"
	VerificationVerified = "verified"

	VerifyByDescriptionCode = "description_code"

	// StatusCoOwnerPending marks the caller's proof request on a channel others verified.
	StatusCoOwnerPending = "coowner_pending"
)

// Destination sources.
const SourcePasted = "pasted"

// Audit actions, written in the same transaction as the change.
const (
	ActionVerified          = "verified"
	ActionOwnerAdded        = "owner_added"
	ActionOwnerRemoved      = "owner_removed"
	ActionSpaceLinked       = "space_linked"
	ActionSpaceUnlinked     = "space_unlinked"
	ActionKeySaved          = "key_saved"
	ActionKeyReplaced       = "key_replaced"
	ActionKeyForgotten      = "key_forgotten"
	ActionKeyUsed           = "key_used"
	ActionKeyOpenFailed     = "key_open_failed"
	ActionBackgroundAdded   = "background_added"
	ActionBackgroundDeleted = "background_deleted"
	ActionDefaultChanged    = "default_changed"
)

// Reasons on owner_added / owner_removed rows.
const (
	ReasonProof            = "proof"
	ReasonDisplacedByProof = "displaced_by_proof"
	ReasonRemovedByOwner   = "removed_by_owner"
	ReasonLeft             = "account_deleted"
)

// DefaultCodePrefix starts a verification code pasted into a channel
// description, e.g. "askstage-7Q2M9K".
const DefaultCodePrefix = "askstage-"
