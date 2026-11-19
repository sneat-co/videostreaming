package dto4videostreaming

import "time"

// DestinationView is a saved destination as its channel's owners see it:
// the write-only pattern, so no key, envelope or nonce, ever.
type DestinationView struct {
	ID              string     `json:"id"`
	Platform        string     `json:"platform"`
	Orientation     string     `json:"orientation"`
	Label           string     `json:"label,omitempty"`
	IngestURL       string     `json:"ingestURL"`
	KeyLast4        string     `json:"keyLast4,omitempty"`
	KeyVersion      int        `json:"keyVersion"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	UpdatedByUserID string     `json:"updatedByUserID"`
	LastUsedAt      *time.Time `json:"lastUsedAt,omitempty"`
}

// LinkedSpace is one Space allowed to stream to the channel.
type LinkedSpace struct {
	SpaceID        string    `json:"spaceID"`
	LinkedAt       time.Time `json:"linkedAt"`
	LinkedByUserID string    `json:"linkedByUserID"`
}

// DefaultDestinations are the destinations a show uses when it names none.
type DefaultDestinations struct {
	Landscape []string `json:"landscape,omitempty" firestore:"landscape,omitempty"`
	Portrait  string   `json:"portrait,omitempty" firestore:"portrait,omitempty"`
}

// ChannelView is the full channel as an owner sees it.
type ChannelView struct {
	Platform            string              `json:"platform"`
	ChannelID           string              `json:"channelID"`
	Title               string              `json:"title"`
	Handle              string              `json:"handle,omitempty"`
	Status              string              `json:"status"`
	VerifiedAt          *time.Time          `json:"verifiedAt,omitempty"`
	OwnerUserIDs        []string            `json:"ownerUserIDs"`
	Spaces              []LinkedSpace       `json:"spaces"`
	Destinations        []DestinationView   `json:"destinations"`
	Backgrounds         []BackgroundOption  `json:"backgrounds"`
	Presets             []BackgroundOption  `json:"presets"`
	Default             BackgroundChoice    `json:"default"`
	VerticalByDefault   bool                `json:"verticalByDefault"`
	DefaultDestinations DefaultDestinations `json:"defaultDestinations"`
}

// ClaimView answers a claim: the code to paste into the channel description.
type ClaimView struct {
	Platform  string    `json:"platform"`
	ChannelID string    `json:"channelID"`
	Title     string    `json:"title"`
	Handle    string    `json:"handle,omitempty"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// ChannelSummary is one row of "my channels": verified ones the user owns
// and the user's own pending claims (with the code).
type ChannelSummary struct {
	Platform  string     `json:"platform"`
	ChannelID string     `json:"channelID"`
	Title     string     `json:"title"`
	Handle    string     `json:"handle,omitempty"`
	Status    string     `json:"status"`
	Claim     *ClaimView `json:"claim,omitempty"`
}

// HandleView answers a public handle lookup (no user): the verified channel
// that currently has the handle.
type HandleView struct {
	Platform  string   `json:"platform"`
	ChannelID string   `json:"channelID"`
	Handle    string   `json:"handle"` // "@TheCreator", YouTube casing
	Title     string   `json:"title"`
	SpaceIDs  []string `json:"spaceIDs"` // the channel's linked Spaces
}
