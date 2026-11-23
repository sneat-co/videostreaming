package dto4videostreaming

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sneat-co/videostreaming/backend/const4videostreaming"
)

var (
	// YouTubeChannelID is YouTube's immutable channel ID, the same pattern
	// amastage showpurchase uses.
	YouTubeChannelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	destinationID    = regexp.MustCompile(`^[A-Za-z0-9]{6}$`)
	backgroundID     = regexp.MustCompile(`^bg_[A-Za-z0-9]{6}$`)
	mediaID          = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
)

// ValidateChannelID checks a YouTube channel ID.
func ValidateChannelID(id string) error {
	if !YouTubeChannelID.MatchString(id) {
		return Invalid("channelID")
	}
	return nil
}

// ValidateDestinationID checks a server-generated destination ID.
func ValidateDestinationID(id string) error {
	if !destinationID.MatchString(id) {
		return Invalid("destinationID")
	}
	return nil
}

// ValidateBackgroundID checks a server-generated background ID.
func ValidateBackgroundID(id string) error {
	if !backgroundID.MatchString(id) {
		return Invalid("backgroundID")
	}
	return nil
}

// ValidateRecordID checks a user, Space or show ID that becomes part of a
// document path or a map key.
func ValidateRecordID(name, id string, maxBytes int) error {
	if id == "" || len(id) > maxBytes || strings.ContainsAny(id, "/.") || strings.TrimSpace(id) != id {
		return Invalid("%s", name)
	}
	return nil
}

// ValidateOrientation accepts landscape or portrait.
func ValidateOrientation(o string) error {
	if o != const4videostreaming.OrientationLandscape && o != const4videostreaming.OrientationPortrait {
		return Invalid("orientation")
	}
	return nil
}

// ValidateText checks a short single-line display text.
func ValidateText(name, v string, maxRunes int) error {
	if utf8.RuneCountInString(v) > maxRunes || !utf8.ValidString(v) {
		return Invalid("%s too long", name)
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return Invalid("%s has control characters", name)
		}
	}
	return nil
}

// ChannelRequest names one channel.
type ChannelRequest struct {
	ChannelID string `json:"channelID"`
}

// Validate checks the channel ID.
func (r ChannelRequest) Validate() error { return ValidateChannelID(r.ChannelID) }

// ClaimChannelRequest starts (or repeats) a description-code claim. Channel
// is a UC… ID, an @handle or a youtube.com channel URL.
type ClaimChannelRequest struct {
	Channel string `json:"channel"`
}

// Validate checks the locator length.
func (r ClaimChannelRequest) Validate() error {
	if strings.TrimSpace(r.Channel) == "" || len(r.Channel) > const4videostreaming.MaxChannelLocator {
		return Invalid("channel")
	}
	return nil
}

// OwnerRequest adds or removes one owner.
type OwnerRequest struct {
	ChannelID string `json:"channelID"`
	UserID    string `json:"userID"`
}

// Validate checks both IDs.
func (r OwnerRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	return ValidateRecordID("userID", r.UserID, const4videostreaming.MaxUserIDBytes)
}

// SpaceLinkRequest links or unlinks a Space.
type SpaceLinkRequest struct {
	ChannelID string `json:"channelID"`
	SpaceID   string `json:"spaceID"`
}

// Validate checks both IDs.
func (r SpaceLinkRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	return ValidateRecordID("spaceID", r.SpaceID, const4videostreaming.MaxSpaceIDBytes)
}

// SaveDestinationRequest saves a new destination (no DestinationID) or
// replaces the key of an existing one. Key is always required: the server
// never returns a key, so a replace without one is meaningless.
type SaveDestinationRequest struct {
	ChannelID     string `json:"channelID"`
	DestinationID string `json:"destinationID,omitempty"`
	Orientation   string `json:"orientation"`
	Label         string `json:"label,omitempty"`
	IngestURL     string `json:"ingestURL"`
	Key           Secret `json:"key"`
}

// Validate checks every field. Its errors never contain the key.
func (r SaveDestinationRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	if r.DestinationID != "" {
		if err := ValidateDestinationID(r.DestinationID); err != nil {
			return err
		}
	}
	if err := ValidateOrientation(r.Orientation); err != nil {
		return err
	}
	if err := ValidateText("label", r.Label, const4videostreaming.MaxLabelRunes); err != nil {
		return err
	}
	if err := ValidateIngestURL(r.IngestURL); err != nil {
		return err
	}
	return ValidateStreamKey(r.Key)
}

// ValidateIngestURL accepts rtmp/rtmps URLs with a host and refuses user
// info, a query or a fragment, so no credential can hide in the URL.
func ValidateIngestURL(raw string) error {
	if raw == "" || len(raw) > const4videostreaming.MaxIngestURLBytes {
		return Invalid("ingestURL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Invalid("ingestURL")
	}
	if u.Scheme != "rtmp" && u.Scheme != "rtmps" || u.Hostname() == "" {
		return Invalid("ingestURL: rtmp or rtmps with a host")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(raw, "?#@") {
		return Invalid("ingestURL: no user info, query or fragment")
	}
	return nil
}

// ValidateStreamKey checks a pasted key without echoing it.
func ValidateStreamKey(key Secret) error {
	v := key.Reveal()
	if v == "" || len(v) > const4videostreaming.MaxStreamKeyBytes {
		return Invalid("key")
	}
	for _, r := range v {
		if r <= ' ' || r == '/' || r == 0x7f || r > unicode.MaxASCII {
			return Invalid("key: printable ASCII without spaces or slashes")
		}
	}
	return nil
}

// DestinationRequest names one destination.
type DestinationRequest struct {
	ChannelID     string `json:"channelID"`
	DestinationID string `json:"destinationID"`
}

// Validate checks both IDs.
func (r DestinationRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	return ValidateDestinationID(r.DestinationID)
}

// Focus is the crop centre, 0..1 on both axes.
type Focus struct {
	X float64 `json:"x" firestore:"x"`
	Y float64 `json:"y" firestore:"y"`
}

// Validate keeps both coordinates within 0..1.
func (f Focus) Validate() error {
	if f.X < 0 || f.X > 1 || f.Y < 0 || f.Y > 1 {
		return Invalid("focus")
	}
	return nil
}

// AddBackgroundRequest adds a finished media upload as a background.
type AddBackgroundRequest struct {
	ChannelID string `json:"channelID"`
	MediaID   string `json:"mediaID"`
	Title     string `json:"title,omitempty"`
	Focus     *Focus `json:"focus,omitempty"`
}

// Validate checks every field.
func (r AddBackgroundRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	if !mediaID.MatchString(r.MediaID) {
		return Invalid("mediaID")
	}
	if err := ValidateText("title", r.Title, const4videostreaming.MaxTitleRunes); err != nil {
		return err
	}
	if r.Focus != nil {
		return r.Focus.Validate()
	}
	return nil
}

// BackgroundRequest names one background.
type BackgroundRequest struct {
	ChannelID    string `json:"channelID"`
	BackgroundID string `json:"backgroundID"`
}

// Validate checks both IDs.
func (r BackgroundRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	return ValidateBackgroundID(r.BackgroundID)
}

// SetDefaultsRequest changes the channel's default background, the
// "vertical by default" toggle and/or the default destinations; a nil field
// is left unchanged. An empty PortraitDestinationID clears it (and turns
// vertical off).
type SetDefaultsRequest struct {
	ChannelID               string            `json:"channelID"`
	Background              *BackgroundChoice `json:"background,omitempty"`
	VerticalByDefault       *bool             `json:"verticalByDefault,omitempty"`
	LandscapeDestinationIDs *[]string         `json:"landscapeDestinationIDs,omitempty"`
	PortraitDestinationID   *string           `json:"portraitDestinationID,omitempty"`
}

// Validate checks the channel and that something changes.
func (r SetDefaultsRequest) Validate() error {
	if err := ValidateChannelID(r.ChannelID); err != nil {
		return err
	}
	if r.Background == nil && r.VerticalByDefault == nil && r.LandscapeDestinationIDs == nil && r.PortraitDestinationID == nil {
		return Invalid("nothing to change")
	}
	if ids := r.LandscapeDestinationIDs; ids != nil {
		if len(*ids) > const4videostreaming.MaxLandscapeTargets {
			return Invalid("at most 2 landscape defaults")
		}
		for i, id := range *ids {
			if err := ValidateDestinationID(id); err != nil {
				return err
			}
			for _, prev := range (*ids)[:i] {
				if prev == id {
					return Invalid("duplicate destination")
				}
			}
		}
	}
	if p := r.PortraitDestinationID; p != nil && *p != "" {
		if err := ValidateDestinationID(*p); err != nil {
			return err
		}
		if ids := r.LandscapeDestinationIDs; ids != nil && slices.Contains(*ids, *p) {
			return Invalid("a destination is landscape or portrait, not both")
		}
	}
	if r.Background != nil {
		if r.Background.IsEmpty() {
			return Invalid("background: choose a preset or a backgroundID")
		}
		return r.Background.Validate()
	}
	return nil
}
