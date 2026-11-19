package dto4videostreaming

// The shapes of lane contract §3/§4: the sneat-go host adapts them 1:1 to
// askstage's facade4askstage.StreamChannels port.

// BackgroundChoice picks a background: exactly one of Preset and
// BackgroundID, or both empty for the channel default.
type BackgroundChoice struct {
	Preset       string `json:"preset,omitempty" firestore:"preset,omitempty"`
	BackgroundID string `json:"backgroundID,omitempty" firestore:"backgroundID,omitempty"`
}

// IsEmpty reports the "channel default" choice.
func (c BackgroundChoice) IsEmpty() bool { return c.Preset == "" && c.BackgroundID == "" }

// Validate refuses a choice naming both.
func (c BackgroundChoice) Validate() error {
	if c.Preset != "" && c.BackgroundID != "" {
		return Invalid("background: preset and backgroundID are exclusive")
	}
	return nil
}

// SavedDestination is a destination as a picker sees it: never key material.
type SavedDestination struct {
	ID          string `json:"id"`
	Orientation string `json:"orientation"`
	Label       string `json:"label,omitempty"`
	KeyLast4    string `json:"keyLast4,omitempty"`
	Platform    string `json:"platform"`
}

// BackgroundOption is one pickable background with both orientation URLs.
type BackgroundOption struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	LandscapeURL string `json:"landscapeURL"`
	PortraitURL  string `json:"portraitURL"`
	Preset       bool   `json:"preset,omitempty"`
}

// StreamChannel is a channel linked to a Space, for the show's pickers.
type StreamChannel struct {
	Platform          string             `json:"platform"`
	ChannelID         string             `json:"channelID"`
	Title             string             `json:"title"`
	Handle            string             `json:"handle,omitempty"`
	VerticalByDefault bool               `json:"verticalByDefault"`
	Destinations      []SavedDestination `json:"destinations"`
	Backgrounds       []BackgroundOption `json:"backgrounds"`
	Presets           []BackgroundOption `json:"presets"`
	Default           BackgroundChoice   `json:"default"`
}

// ChannelGoLive asks for the decrypted destinations and background URLs of
// one show going live. Empty DestinationIDs means the channel defaults
// (landscape, plus portrait when the channel streams vertical by default).
type ChannelGoLive struct {
	UserID         string
	SpaceID        string
	ShowID         string
	Platform       string
	ChannelID      string
	DestinationIDs []string
	Background     BackgroundChoice
}

// StreamBackgroundURLs are resolved https URLs, one per orientation.
type StreamBackgroundURLs struct {
	Landscape string `json:"landscape,omitempty"`
	Portrait  string `json:"portrait,omitempty"`
}

// ResolvedChannelStream is the go-live answer. It holds decrypted keys: keep
// it in memory, hand it to the driver and drop it.
type ResolvedChannelStream struct {
	Landscape  []StreamTarget
	Portrait   *StreamTarget
	Background StreamBackgroundURLs
}
